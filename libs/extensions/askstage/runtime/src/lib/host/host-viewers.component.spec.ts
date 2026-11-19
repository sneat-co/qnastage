import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { HostViewersComponent } from './host-viewers.component';
import { ViewerRolesSource } from './viewer-roles-source';

function mount(demo = false) {
  const source = {
    grant: vi.fn(async (_c: string, id: string) => ({
      contactID: id,
      role: 'viewer',
    })),
    revoke: vi.fn(async (_c: string, id: string) => ({
      contactID: id,
      role: 'viewer',
    })),
  };
  TestBed.configureTestingModule({
    imports: [HostViewersComponent],
    providers: [{ provide: ViewerRolesSource, useValue: source }],
  });
  const fixture = TestBed.createComponent(HostViewersComponent);
  fixture.componentRef.setInput('code', 'rc8zf4');
  fixture.componentRef.setInput('demo', demo);
  fixture.detectChanges();
  const input = (v: string) => {
    fixture.nativeElement
      .querySelector('[data-test=viewer-contact]')
      .dispatchEvent(new CustomEvent('ionInput', { detail: { value: v } }));
    fixture.detectChanges();
  };
  const click = async (name: string) => {
    fixture.nativeElement.querySelector(`[data-test=${name}]`).click();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  return { fixture, source, input, click };
}
const text = (f: { nativeElement: HTMLElement }) => f.nativeElement.textContent;

afterEach(() => TestBed.resetTestingModule());

describe('host viewers card', () => {
  it('adds a viewer through grant with role viewer and lists them', async () => {
    const h = mount();
    h.input('guest1');
    await h.click('add-viewer');
    expect(h.source.grant).toHaveBeenCalledWith(
      'rc8zf4',
      'guest1',
      expect.any(AbortSignal),
    );
    expect(text(h.fixture)).toContain('Viewer added');
    expect(
      h.fixture.nativeElement.querySelectorAll('[data-test=viewer-row]'),
    ).toHaveLength(1);
  });
  it('removes a listed viewer and a typed contact through revoke', async () => {
    const h = mount();
    h.input('guest1');
    await h.click('add-viewer');
    h.fixture.nativeElement
      .querySelector('[data-test=viewer-row] ion-button')
      .click();
    await h.fixture.whenStable();
    h.fixture.detectChanges();
    expect(h.source.revoke).toHaveBeenCalledWith(
      'rc8zf4',
      'guest1',
      expect.any(AbortSignal),
    );
    expect(
      h.fixture.nativeElement.querySelectorAll('[data-test=viewer-row]'),
    ).toHaveLength(0);
    h.input('typed');
    await h.click('remove-viewer');
    expect(h.source.revoke).toHaveBeenLastCalledWith(
      'rc8zf4',
      'typed',
      expect.any(AbortSignal),
    );
    expect(text(h.fixture)).toContain('Viewer removed');
  });
  it('says 20 for a show and 2 for a demo when the limit is reached', async () => {
    for (const [demo, expected] of [
      [false, 'A show can have up to 20 viewers.'],
      [true, 'A demo can have up to 2 viewers.'],
    ] as const) {
      const h = mount(demo);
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
});
