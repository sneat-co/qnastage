import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { HostViewersComponent } from './host-viewers.component';
import { ViewerRolesSource, type ShowViewers } from './viewer-roles-source';

function mount(demo = false, initial: ShowViewers | Error = ok([], 20)) {
  let current: ShowViewers | Error = initial;
  const source = {
    list: vi.fn(async () => {
      if (current instanceof Error) throw current;
      return current;
    }),
    grant: vi.fn(async (_c: string, id: string) => {
      if (!(current instanceof Error))
        current = ok(
          [...current.viewers, { contactID: id, name: `Name ${id}` }],
          current.limit,
        );
      return { contactID: id, role: 'viewer' };
    }),
    revoke: vi.fn(async (_c: string, id: string) => {
      if (!(current instanceof Error))
        current = ok(
          current.viewers.filter((v) => v.contactID !== id),
          current.limit,
        );
      return { contactID: id, role: 'viewer' };
    }),
  };
  TestBed.configureTestingModule({
    imports: [HostViewersComponent],
    providers: [{ provide: ViewerRolesSource, useValue: source }],
  });
  const fixture = TestBed.createComponent(HostViewersComponent);
  fixture.componentRef.setInput('code', 'rc8zf4');
  fixture.componentRef.setInput('demo', demo);
  fixture.detectChanges();
  const settle = async () => {
    await fixture.whenStable();
    await Promise.resolve();
    fixture.detectChanges();
  };
  const input = (v: string) => {
    fixture.nativeElement
      .querySelector('[data-test=viewer-contact]')
      .dispatchEvent(new CustomEvent('ionInput', { detail: { value: v } }));
    fixture.detectChanges();
  };
  const click = async (name: string) => {
    fixture.nativeElement.querySelector(`[data-test=${name}]`).click();
    await settle();
  };
  return { fixture, source, input, click, settle };
}
function ok(viewers: { contactID: string; name: string }[], limit: number) {
  return { viewers, limit };
}
const text = (f: { nativeElement: HTMLElement }) => f.nativeElement.textContent;
const rows = (f: { nativeElement: HTMLElement }) =>
  f.nativeElement.querySelectorAll('[data-test=viewer-row]');

afterEach(() => TestBed.resetTestingModule());

describe('host viewers card', () => {
  it('lists the current viewers by name with "n of limit"', async () => {
    const h = mount(false, ok([{ contactID: 'c1', name: 'Ann Viewer' }], 20));
    await h.settle();
    expect(h.source.list).toHaveBeenCalledWith(
      'rc8zf4',
      expect.any(AbortSignal),
    );
    expect(text(h.fixture)).toContain('1 of 20 viewers');
    expect(text(h.fixture)).toContain('Ann Viewer');
    expect(rows(h.fixture)).toHaveLength(1);
  });
  it('adds a viewer through grant and reads the list again', async () => {
    const h = mount();
    await h.settle();
    h.input('guest1');
    await h.click('add-viewer');
    expect(h.source.grant).toHaveBeenCalledWith(
      'rc8zf4',
      'guest1',
      expect.any(AbortSignal),
    );
    expect(h.source.list).toHaveBeenCalledTimes(2);
    expect(text(h.fixture)).toContain('Viewer added');
    expect(text(h.fixture)).toContain('Name guest1');
    expect(text(h.fixture)).toContain('1 of 20 viewers');
  });
  it('removes a listed viewer through revoke and reads the list again', async () => {
    const h = mount(false, ok([{ contactID: 'c1', name: 'Ann' }], 20));
    await h.settle();
    h.fixture.nativeElement
      .querySelector('[data-test=viewer-row] ion-button')
      .click();
    await h.settle();
    expect(h.source.revoke).toHaveBeenCalledWith(
      'rc8zf4',
      'c1',
      expect.any(AbortSignal),
    );
    expect(rows(h.fixture)).toHaveLength(0);
    expect(text(h.fixture)).toContain('0 of 20 viewers');
  });
  it('shows the demo limit of 2', async () => {
    const h = mount(true, ok([], 2));
    await h.settle();
    expect(text(h.fixture)).toContain('0 of 2 viewers');
  });
  it('says 20 for a show and 2 for a demo when the limit is reached', async () => {
    for (const [demo, expected] of [
      [false, 'A show can have up to 20 viewers.'],
      [true, 'A demo can have up to 2 viewers.'],
    ] as const) {
      const h = mount(demo);
      await h.settle();
      h.source.grant.mockRejectedValueOnce({
        status: 409,
        error: { error: { code: 'viewer_limit' } },
      });
      h.input('another');
      await h.click('add-viewer');
      expect(
        h.fixture.nativeElement.querySelector('[data-test=viewers-problem]')
          .textContent,
      ).toContain(expected);
      TestBed.resetTestingModule();
    }
  });
  it('still adds and removes by contact ID when the list is unavailable', async () => {
    const h = mount(false, new Error('503'));
    await h.settle();
    expect(
      h.fixture.nativeElement.querySelector('[data-test=viewer-list-problem]'),
    ).toBeTruthy();
    h.input('typed');
    await h.click('remove-viewer');
    expect(h.source.revoke).toHaveBeenCalledWith(
      'rc8zf4',
      'typed',
      expect.any(AbortSignal),
    );
  });
});
