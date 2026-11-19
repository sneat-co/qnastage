import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { HostViewersComponent } from './host-viewers.component';
import { ViewerRolesSource, type ShowViewers } from './viewer-roles-source';

function mount(demo = false, initial: ShowViewers | Error = ok([], 20)) {
  let current: ShowViewers | Error = initial;
  const source = {
    contacts: vi.fn(async (_c: string, q: string) => [
      { contactID: 'g1', name: `Guest ${q}` },
      { contactID: 'c1', name: 'Ann Viewer' },
    ]),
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
    await vi.advanceTimersByTimeAsync(0);
    fixture.detectChanges();
  };
  const search = async (q: string) => {
    fixture.nativeElement
      .querySelector('[data-test=viewer-search]')
      .dispatchEvent(new CustomEvent('ionInput', { detail: { value: q } }));
    fixture.detectChanges();
    await vi.advanceTimersByTimeAsync(300);
    await settle();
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
  return { fixture, source, input, click, settle, search };
}
function ok(viewers: { contactID: string; name: string }[], limit: number) {
  return { viewers, limit };
}
const text = (f: { nativeElement: HTMLElement }) => f.nativeElement.textContent;
const rows = (f: { nativeElement: HTMLElement }) =>
  f.nativeElement.querySelectorAll('[data-test=viewer-row]');

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  TestBed.resetTestingModule();
});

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
    await h.search('gu');
    h.fixture.nativeElement.querySelector('[data-test=add-result]').click();
    await h.settle();
    expect(h.source.grant).toHaveBeenCalledWith(
      'rc8zf4',
      'g1',
      expect.any(AbortSignal),
    );
    expect(h.source.list).toHaveBeenCalledTimes(2);
    expect(text(h.fixture)).toContain('Viewer added');
    expect(text(h.fixture)).toContain('Name g1');
    expect(text(h.fixture)).toContain('1 of 20 viewers');
  });
  it('searches after a pause, shows names and leaves out people who are viewers already', async () => {
    const h = mount(false, ok([{ contactID: 'c1', name: 'Ann Viewer' }], 20));
    await h.settle();
    await h.search('a');
    expect(h.source.contacts).not.toHaveBeenCalled();
    expect(text(h.fixture)).toContain('Type at least 2 letters');
    await h.search('an');
    expect(h.source.contacts).toHaveBeenCalledOnce();
    expect(h.source.contacts).toHaveBeenCalledWith(
      'rc8zf4',
      'an',
      expect.any(AbortSignal),
    );
    const results = h.fixture.nativeElement.querySelectorAll(
      '[data-test=search-result]',
    );
    expect(results).toHaveLength(1);
    expect(results[0].textContent).toContain('Guest an');
  });
  it('says plainly when nobody matches', async () => {
    const h = mount();
    h.source.contacts.mockResolvedValueOnce([]);
    await h.settle();
    await h.search('zz');
    expect(text(h.fixture)).toContain('No one matches');
  });
  it('shows the typed contact ID fallback only after the search is unavailable', async () => {
    const h = mount();
    await h.settle();
    expect(
      h.fixture.nativeElement.querySelector('[data-test=viewer-contact]'),
    ).toBeNull();
    h.source.contacts.mockRejectedValueOnce({ status: 503 });
    await h.search('an');
    expect(text(h.fixture)).toContain('Searching people is not available');
    h.input('typed');
    await h.click('add-viewer');
    expect(h.source.grant).toHaveBeenCalledWith(
      'rc8zf4',
      'typed',
      expect.any(AbortSignal),
    );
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
      await h.search('an');
      h.fixture.nativeElement.querySelector('[data-test=add-result]').click();
      await h.settle();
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
    h.source.contacts.mockRejectedValueOnce({ status: 503 });
    await h.search('an');
    h.input('typed');
    await h.click('remove-viewer');
    expect(h.source.revoke).toHaveBeenCalledWith(
      'rc8zf4',
      'typed',
      expect.any(AbortSignal),
    );
  });
  it('keeps searching after a bad query (400) or a network error', async () => {
    const h = mount();
    await h.settle();
    h.source.contacts.mockRejectedValueOnce({ status: 400 });
    await h.search('an');
    expect(text(h.fixture)).toContain('Use 2 to 64 letters.');
    expect(
      h.fixture.nativeElement.querySelector('[data-test=search-unavailable]'),
    ).toBeNull();
    h.source.contacts.mockRejectedValueOnce({ status: 0 });
    await h.search('ann');
    expect(text(h.fixture)).toContain('Type again to retry');
    await h.search('anna');
    expect(
      h.fixture.nativeElement.querySelectorAll('[data-test=search-result]')
        .length,
    ).toBeGreaterThan(0);
  });
  it('counts code points: one emoji is one character, 65 are too many', async () => {
    const h = mount();
    await h.settle();
    await h.search('😀');
    expect(h.source.contacts).not.toHaveBeenCalled();
    expect(text(h.fixture)).toContain('Type at least 2 letters');
    await h.search('😀😀');
    expect(h.source.contacts).toHaveBeenCalledOnce();
    await h.search('a'.repeat(65));
    expect(h.source.contacts).toHaveBeenCalledOnce();
    expect(text(h.fixture)).toContain('Use 2 to 64 letters.');
  });
  it('offers the typed ID for a host who is not a Space member (404)', async () => {
    const h = mount();
    await h.settle();
    h.source.contacts.mockRejectedValueOnce({ status: 404 });
    await h.search('an');
    expect(
      h.fixture.nativeElement.querySelector('[data-test=search-unavailable]')
        .textContent,
    ).toContain('You can add viewers by their contact ID');
    expect(
      h.fixture.nativeElement.querySelector('[data-test=viewer-contact]'),
    ).toBeTruthy();
  });
});
