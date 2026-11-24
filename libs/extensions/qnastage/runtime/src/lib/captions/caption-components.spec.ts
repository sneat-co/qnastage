import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { HttpErrorResponse } from '@angular/common/http';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CaptionRejoinComponent } from './caption-rejoin.component';
import {
  CaptionSource,
  OwnCaption,
  StreamBannerSource,
  type CaptionRow,
  type ShowCaption,
} from './caption-source';
import { HostCaptionsComponent } from './host-captions.component';
import { MyCaptionComponent } from './my-caption.component';
import { CAPTION_POLL_MS } from './caption-tick';
import { RoomCallHub } from './room-call';

const base: ShowCaption = {
  userID: 'u_guest',
  userLine: 'Guest',
  agreed: 'Guest',
  effective: 'Guest',
  state: 'agreed',
  rev: 1,
};
const stale = () =>
  new HttpErrorResponse({ status: 409, error: { error: { code: 'stale' } } });

function sourceMock(caption: ShowCaption | Error = base) {
  return {
    get:
      caption instanceof Error
        ? vi.fn().mockRejectedValue(caption)
        : vi.fn().mockResolvedValue(caption),
    list: vi.fn().mockResolvedValue([base]),
    set: vi.fn(
      async (_c, line: string) =>
        ({
          ...base,
          userLine: line,
          state: 'awaiting-moderator',
          rev: 2,
        }) as ShowCaption,
    ),
    accept: vi.fn(async () => ({ ...base, rev: 3 })),
    reject: vi.fn(
      async () =>
        ({
          ...base,
          state: 'rejected-by-user',
          moderatorLine: 'Guest - Chef',
          rev: 3,
        }) as ShowCaption,
    ),
    requestRejoin: vi.fn(async () => ({ ...base, rev: 4 })),
  };
}
/** OwnCaption without the sharing window: every read reaches the source. */
function passThrough(source: ReturnType<typeof sourceMock>) {
  return {
    get: (code: string) => source.get(code, new AbortController().signal),
    forget: vi.fn(),
  };
}
function must<T>(v: T | undefined): T {
  if (v === undefined) throw new Error('missing');
  return v;
}
const flush = () => new Promise((r) => setTimeout(r));
const el = (f: { nativeElement: HTMLElement }, name: string) =>
  f.nativeElement.querySelector(`[data-test="${name}"]`) as HTMLElement | null;

afterEach(() => TestBed.resetTestingModule());

describe('the guest\'s "your caption" at join', () => {
  function mount(caption: ShowCaption | Error = base) {
    const source = sourceMock(caption);
    TestBed.configureTestingModule({
      imports: [MyCaptionComponent],
      providers: [
        { provide: CaptionSource, useValue: source },
        { provide: OwnCaption, useValue: passThrough(source) },
      ],
    });
    const f = TestBed.createComponent(MyCaptionComponent);
    f.componentRef.setInput('code', 'abc123');
    const states: (string | undefined)[] = [];
    f.componentInstance.stateChange.subscribe((c) => states.push(c?.state));
    f.detectChanges();
    return { f, c: f.componentInstance, source, states };
  }
  it("shows the host's line with Accept and Reject; rejecting blocks the join", async () => {
    const h = mount({
      ...base,
      state: 'awaiting-user',
      moderatorLine: 'Guest - Chef',
      effective: 'Guest - Chef',
    });
    await flush();
    h.f.detectChanges();
    expect(el(h.f, 'my-caption')?.innerHTML).toContain('Guest - Chef');
    expect(el(h.f, 'caption-proposal')?.innerHTML).toContain(
      'Your host set your caption to',
    );
    await h.c.reject(must(h.c.$caption()));
    h.f.detectChanges();
    expect(el(h.f, 'caption-blocked')?.innerHTML).toContain(
      'wait for the host to accept yours',
    );
    expect(el(h.f, 'reject-caption')).toBeNull();
    expect(el(h.f, 'accept-caption')).not.toBeNull();
    expect(el(h.f, 'caption-proposal')?.innerHTML).toContain('You rejected');
    await h.c.accept(must(h.c.$caption()));
    expect(h.states).toEqual(['awaiting-user', 'rejected-by-user', 'agreed']);
  });
  it("edits one's own line, and refreshes on a stale revision", async () => {
    const h = mount();
    await flush();
    h.f.detectChanges();
    el(h.f, 'edit-my-caption')?.click();
    h.f.detectChanges();
    expect(h.c.$draft()).toBe('Guest');
    h.c.$draft.set('Guest - Chef');
    await h.c.save(must(h.c.$caption()));
    h.f.detectChanges();
    expect(h.c.$editing()).toBe(false);
    expect(el(h.f, 'caption-counter')?.innerHTML).toContain('Guest - Chef');
    h.source.set.mockRejectedValueOnce(stale());
    h.c.$editing.set(true);
    await h.c.save(must(h.c.$caption()));
    expect(h.c.$problem()).toContain('changed meanwhile');
    expect(h.c.$editing()).toBe(true);
    h.source.accept.mockRejectedValueOnce(new Error('x'));
    await h.c.accept(must(h.c.$caption()));
    expect(h.c.$problem()).toContain('could not be saved');
    h.f.detectChanges();
  });
  it('says nothing before the show has a caption for the person', async () => {
    const h = mount(new Error('caption_not_found'));
    await flush();
    h.f.detectChanges();
    expect(el(h.f, 'my-caption')).toBeNull();
    expect(h.states).toEqual([undefined]);
  });
  it('ignores a second press while busy', async () => {
    const h = mount();
    await flush();
    h.c.$busy.set(true);
    await h.c.accept(base);
    expect(h.source.accept).not.toHaveBeenCalled();
  });
  it('reads the caption again on the page tick, not while busy', async () => {
    vi.useFakeTimers();
    try {
      const h = mount();
      expect(h.source.get).toHaveBeenCalledTimes(1);
      await vi.advanceTimersByTimeAsync(CAPTION_POLL_MS);
      expect(h.source.get).toHaveBeenCalledTimes(2);
      h.c.$busy.set(true);
      await vi.advanceTimersByTimeAsync(CAPTION_POLL_MS);
      expect(h.source.get).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('a new caption mid-call', () => {
  const joinedAt = Date.parse('2026-11-21T17:59:00Z');
  let joined: ReturnType<typeof signal<boolean>>;
  let joins: ReturnType<typeof signal<number>>;
  let localName: ReturnType<typeof signal<string | undefined>>;
  let hub: {
    joined: typeof joined;
    joins: typeof joins;
    localName: typeof localName;
    joinedAt: ReturnType<typeof signal<number | undefined>>;
    rename: ReturnType<typeof vi.fn>;
    rejoin: ReturnType<typeof vi.fn>;
  };
  beforeEach(() => {
    joined = signal(false);
    joins = signal(0);
    localName = signal<string | undefined>(undefined);
    hub = {
      joined,
      joins,
      localName,
      joinedAt: signal<number | undefined>(joinedAt),
      rename: vi.fn(),
      rejoin: vi.fn(async () => true),
    };
  });
  function mount() {
    const source = sourceMock();
    TestBed.configureTestingModule({
      imports: [CaptionRejoinComponent],
      providers: [
        { provide: CaptionSource, useValue: source },
        { provide: OwnCaption, useValue: passThrough(source) },
        { provide: RoomCallHub, useValue: hub },
      ],
    });
    const f = TestBed.createComponent(CaptionRejoinComponent);
    f.componentRef.setInput('code', 'abc123');
    f.detectChanges();
    return { f, c: f.componentInstance, source };
  }
  async function join(h: ReturnType<typeof mount>, name = 'Guest') {
    localName.set(undefined); // the call left: nobody listed
    h.f.detectChanges();
    joined.set(true);
    joins.update((n) => n + 1);
    h.f.detectChanges();
    localName.set(name);
    h.f.detectChanges();
    await flush();
  }
  it('takes the joined line from the call, applies only a new agreed line, and Apply now reconnects', async () => {
    const h = mount();
    await h.c.poll(); // not joined: nothing
    joined.set(true);
    joins.set(1);
    h.f.detectChanges();
    await h.c.poll(); // no name in the call yet: nothing
    expect(h.source.get).not.toHaveBeenCalled();
    localName.set('Guest');
    h.f.detectChanges();
    await flush();
    h.f.detectChanges();
    expect(el(h.f, 'caption-backstage')?.innerHTML).toContain(
      'Your caption: “Guest”',
    );
    expect(h.c.$pending()).toBeUndefined();
    h.source.get.mockResolvedValue({ ...base, onStream: true });
    await h.c.poll();
    h.f.detectChanges();
    expect(el(h.f, 'caption-on-stream')?.innerHTML).toContain(
      'On the stream as “Guest”',
    );
    h.source.get.mockResolvedValue({ ...base, agreed: 'Guest - Chef' });
    await h.c.poll();
    await h.c.poll();
    h.f.detectChanges();
    expect(hub.rename).toHaveBeenCalledOnce();
    expect(hub.rename).toHaveBeenCalledWith('Guest - Chef');
    expect(el(h.f, 'caption-rejoin')?.innerHTML).toContain('after you rejoin');
    el(h.f, 'apply-caption-now')?.click();
    await flush();
    expect(hub.rejoin).toHaveBeenCalledOnce();
    h.source.get.mockResolvedValue({
      ...base,
      state: 'awaiting-user',
      moderatorLine: 'Guest - Cook',
      effective: 'Guest - Cook',
    });
    await h.c.poll();
    expect(h.c.$pending()).toBeUndefined();
    h.source.get.mockResolvedValue({
      ...base,
      state: 'rejected-by-user',
      agreed: 'Guest - Chef',
    });
    await h.c.poll();
    h.f.detectChanges();
    expect(el(h.f, 'apply-caption-now')).toBeNull();
    await h.c.applyNow();
    expect(hub.rejoin).toHaveBeenCalledOnce();
  });
  it("reconnects itself once for the host's Apply now made after this join", async () => {
    const h = mount();
    await join(h);
    h.source.get.mockResolvedValue({
      ...base,
      agreed: 'New',
      rejoinRequestedAt: '2026-11-21T17:58:00Z',
    });
    await h.c.poll();
    expect(hub.rejoin).not.toHaveBeenCalled();
    h.source.get.mockResolvedValue({
      ...base,
      agreed: 'New',
      rejoinRequestedAt: '2026-11-21T18:00:00Z',
    });
    await h.c.poll();
    await h.c.poll();
    expect(hub.rejoin).toHaveBeenCalledOnce();
    h.source.get.mockRejectedValue(new Error('offline'));
    await h.c.poll();
    joined.set(false);
    h.f.detectChanges();
    await flush();
    expect(h.c.$pending()).toBeUndefined();
    expect(h.c.$onStream()).toBeUndefined();
  });
  it('never reconnects while the person rejects the line (no kick)', async () => {
    const h = mount();
    await join(h);
    h.source.get.mockResolvedValue({
      ...base,
      state: 'rejected-by-user',
      agreed: 'New',
      rejoinRequestedAt: '2026-11-21T18:00:00Z',
    });
    await h.c.poll();
    expect(hub.rejoin).not.toHaveBeenCalled();
  });
  it('a new join takes a new snapshot', async () => {
    const h = mount();
    await join(h, 'Guest');
    await join(h, 'Guest - Chef');
    expect(h.c.$onStream()).toBe('Guest - Chef');
  });
  it('ignores a second Apply now while one runs', async () => {
    const h = mount();
    h.c.$busy.set(true);
    await h.c.applyNow();
    expect(hub.rejoin).not.toHaveBeenCalled();
  });
});

describe('Studio captions and lower third', () => {
  function mount(streaming = true, role: 'host' | 'moderator' = 'host') {
    const source = sourceMock();
    const banners = { set: vi.fn().mockResolvedValue({}) };
    TestBed.configureTestingModule({
      imports: [HostCaptionsComponent],
      providers: [
        { provide: CaptionSource, useValue: source },
        { provide: StreamBannerSource, useValue: banners },
      ],
    });
    const f = TestBed.createComponent(HostCaptionsComponent);
    f.componentRef.setInput('code', 'abc123');
    f.componentRef.setInput('streaming', streaming);
    f.componentRef.setInput('role', role);
    f.detectChanges();
    return { f, c: f.componentInstance, source, banners };
  }
  const onAir: CaptionRow = { ...base, onAir: true, onStream: true };
  it("sets a participant's caption, accepts their counter-proposal and applies it now", async () => {
    const h = mount();
    await flush();
    h.c.$captions.set([
      { ...onAir, state: 'rejected-by-user', userLine: 'Guest - Cook' },
    ]);
    h.f.detectChanges();
    expect(el(h.f, 'counter-proposal')?.innerHTML).toContain('Guest - Cook');
    expect(el(h.f, 'apply-now')).toBeNull();
    expect(el(h.f, 'feature')).toBeNull();
    el(h.f, 'accept-counter')?.click();
    await flush();
    expect(h.source.accept).toHaveBeenCalledWith(
      'abc123',
      1,
      expect.anything(),
      'u_guest',
    );
    h.f.detectChanges();
    expect(h.c.$captions()[0].onAir).toBe(true);
    expect(el(h.f, 'apply-now')).not.toBeNull();
    el(h.f, 'edit-caption-u_guest')?.click();
    h.f.detectChanges();
    h.c.$draft.set('Guest - Chef');
    await h.c.save(h.c.$captions()[0]);
    expect(h.c.$editing()).toBeUndefined();
    h.c.edit(base);
    h.c.edit(base); // toggles closed
    expect(h.c.$editing()).toBeUndefined();
    await h.c.applyNow(h.c.$captions()[0]);
    expect(h.source.requestRejoin).toHaveBeenCalled();
    h.source.set.mockRejectedValueOnce(stale());
    expect(await h.c.save(base)).toBeUndefined();
    expect(h.c.$problem()).toContain('refreshed');
  });
  it("answers the caller's own row as the person, without Apply now", async () => {
    const h = mount();
    const mine: CaptionRow = {
      ...onAir,
      mine: true,
      host: true,
      state: 'awaiting-user',
      moderatorLine: 'Host - Chef',
    };
    h.c.$captions.set([mine]);
    h.f.detectChanges();
    expect(el(h.f, 'apply-now')).toBeNull();
    expect(el(h.f, 'caption-u_guest')?.innerHTML).toContain(
      'Your co-host set your caption',
    );
    el(h.f, 'reject-own')?.click();
    await flush();
    expect(h.source.reject).toHaveBeenCalledWith(
      'abc123',
      1,
      expect.anything(),
    );
    await h.c.accept(mine);
    expect(h.source.accept).toHaveBeenLastCalledWith(
      'abc123',
      1,
      expect.anything(),
      undefined,
    );
    h.c.edit({ ...mine, userLine: 'Host' });
    expect(h.c.$draft()).toBe('Host');
    await h.c.save(mine);
    expect(h.source.set).toHaveBeenLastCalledWith(
      'abc123',
      'Host',
      1,
      expect.anything(),
      undefined,
    );
  });
  it("a moderator neither edits a host's line nor gets the lower third or Apply now", async () => {
    const h = mount(true, 'moderator');
    h.c.$captions.set([
      { ...onAir, host: true, state: 'awaiting-moderator', userLine: 'H' },
      { ...onAir, userID: 'u_g2' },
    ]);
    h.f.detectChanges();
    expect(el(h.f, 'edit-caption-u_guest')).toBeNull();
    expect(el(h.f, 'accept-counter')).toBeNull();
    expect(el(h.f, 'edit-caption-u_g2')).not.toBeNull();
    expect(el(h.f, 'apply-now')).toBeNull();
    expect(el(h.f, 'feature')).toBeNull();
    expect(el(h.f, 'hide-banner')).toBeNull();
  });
  it("features an on-air person's agreed caption and hides it", async () => {
    const h = mount();
    await flush();
    h.c.$captions.set([
      onAir,
      { ...base, userID: 'u_mod' },
      { ...onAir, userID: 'u_backstage', onStream: false },
    ]);
    h.f.detectChanges();
    expect(
      h.f.nativeElement.querySelectorAll('[data-test="feature"]').length,
    ).toBe(1);
    expect(el(h.f, 'edit-caption-u_mod')).toBeNull();
    expect(el(h.f, 'edit-caption-u_backstage')).not.toBeNull();
    await h.c.feature({ ...onAir, agreed: 'Alex T - Founder of QnAStage.tv' });
    expect(h.banners.set).toHaveBeenCalledWith(
      'abc123',
      'u_guest',
      expect.anything(),
    );
    h.f.detectChanges();
    expect(el(h.f, 'banner-on')?.innerHTML).toContain('Alex T - Founder');
    await h.c.hideBanner();
    expect(h.c.$featured()).toBeUndefined();
    h.source.list.mockResolvedValueOnce([{ ...onAir, featured: true }]);
    await h.c.load();
    expect(h.c.$featured()).toBe('Guest');
    h.source.list.mockResolvedValueOnce([onAir]);
    await h.c.load();
    expect(h.c.$featured()).toBeUndefined();
    h.banners.set.mockRejectedValueOnce(new Error('x'));
    expect(await h.c.feature(onAir)).toBe(false);
    expect(h.c.$problem()).toContain('could not be shown');
    h.banners.set.mockRejectedValueOnce(new Error('x'));
    await h.c.hideBanner();
    expect(h.c.$problem()).toContain('could not be hidden');
  });
  it('reads the list again on the page tick, not while editing', async () => {
    vi.useFakeTimers();
    try {
      const h = mount();
      expect(h.source.list).toHaveBeenCalledTimes(1);
      await vi.advanceTimersByTimeAsync(CAPTION_POLL_MS);
      expect(h.source.list).toHaveBeenCalledTimes(2);
      h.c.$editing.set('u_guest');
      await vi.advanceTimersByTimeAsync(CAPTION_POLL_MS);
      expect(h.source.list).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });
  it('explains an empty list and a failed load; no lower third off air', async () => {
    const h = mount(false);
    h.source.list.mockResolvedValueOnce([]);
    await h.c.load();
    h.f.detectChanges();
    expect(el(h.f, 'no-captions')).not.toBeNull();
    expect(el(h.f, 'hide-banner')).toBeNull();
    h.source.list.mockRejectedValueOnce(new Error('x'));
    await h.c.load();
    expect(h.c.$problem()).toContain('could not be loaded');
    h.c.$busy.set(true);
    expect(await h.c.applyNow(base)).toBe(false);
  });
});
