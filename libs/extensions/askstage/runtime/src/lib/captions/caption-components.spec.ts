import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { HttpErrorResponse } from '@angular/common/http';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CaptionRejoinComponent } from './caption-rejoin.component';
import {
  CaptionSource,
  StreamBannerSource,
  type ShowCaption,
} from './caption-source';
import { HostCaptionsComponent } from './host-captions.component';
import { MyCaptionComponent } from './my-caption.component';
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
        ({ ...base, state: 'rejected-by-user', rev: 3 }) as ShowCaption,
    ),
    requestRejoin: vi.fn(async () => ({ ...base, rev: 4 })),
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
      providers: [{ provide: CaptionSource, useValue: source }],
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
    expect(el(h.f, 'caption-blocked')).not.toBeNull();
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
});

describe('a new caption mid-call', () => {
  let joined: ReturnType<typeof signal<boolean>>;
  let joins: ReturnType<typeof signal<number>>;
  let hub: {
    joined: typeof joined;
    joins: typeof joins;
    rename: ReturnType<typeof vi.fn>;
    rejoin: ReturnType<typeof vi.fn>;
  };
  beforeEach(() => {
    joined = signal(false);
    joins = signal(0);
    hub = { joined, joins, rename: vi.fn(), rejoin: vi.fn(async () => true) };
  });
  function mount() {
    const source = sourceMock();
    TestBed.configureTestingModule({
      imports: [CaptionRejoinComponent],
      providers: [
        { provide: CaptionSource, useValue: source },
        { provide: RoomCallHub, useValue: hub },
      ],
    });
    const f = TestBed.createComponent(CaptionRejoinComponent);
    f.componentRef.setInput('code', 'abc123');
    f.detectChanges();
    return { f, c: f.componentInstance, source };
  }
  it('renames in the room now, notes the stream shows it after a rejoin, and Apply now reconnects', async () => {
    const h = mount();
    await h.c.poll(); // not joined: nothing
    joined.set(true);
    joins.set(1);
    h.f.detectChanges();
    await flush();
    await h.c.poll();
    expect(h.c.$pending()).toBeUndefined();
    h.source.get.mockResolvedValue({ ...base, effective: 'Guest - Chef' });
    await h.c.poll();
    await h.c.poll();
    h.f.detectChanges();
    expect(hub.rename).toHaveBeenCalledOnce();
    expect(hub.rename).toHaveBeenCalledWith('Guest - Chef');
    expect(el(h.f, 'caption-rejoin')?.innerHTML).toContain('after you rejoin');
    el(h.f, 'apply-caption-now')?.click();
    await flush();
    expect(hub.rejoin).toHaveBeenCalledOnce();
    h.source.get.mockResolvedValue({ ...base, effective: '' });
    await h.c.poll();
    expect(h.c.$pending()).toBeUndefined();
  });
  it('reconnects itself once when the host pressed Apply now', async () => {
    const h = mount();
    joined.set(true);
    joins.set(1);
    h.f.detectChanges();
    await flush();
    h.source.get.mockResolvedValue({
      ...base,
      effective: 'New',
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
  });
  it('ignores a second Apply now while one runs', async () => {
    const h = mount();
    h.c.$busy.set(true);
    await h.c.applyNow();
    expect(hub.rejoin).not.toHaveBeenCalled();
  });
});

describe('Studio captions and lower third', () => {
  function mount(streaming = true) {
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
    f.detectChanges();
    return { f, c: f.componentInstance, source, banners };
  }
  it("sets a participant's caption, accepts their counter-proposal and applies it now", async () => {
    const h = mount();
    await flush();
    h.c.$captions.set([
      { ...base, state: 'awaiting-moderator', userLine: 'Guest - Cook' },
    ]);
    h.f.detectChanges();
    expect(el(h.f, 'counter-proposal')?.innerHTML).toContain('Guest - Cook');
    el(h.f, 'accept-counter')?.click();
    await flush();
    expect(h.source.accept).toHaveBeenCalledWith(
      'abc123',
      1,
      expect.anything(),
      'u_guest',
    );
    h.f.detectChanges();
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
  it('features a caption in the lower third and hides it', async () => {
    const h = mount();
    await flush();
    await h.c.feature({
      ...base,
      effective: 'Alex T - Founder of AskStage.tv',
    });
    expect(h.banners.set).toHaveBeenCalledWith(
      'abc123',
      { title: 'Alex T', subtitle: 'Founder of AskStage.tv' },
      expect.anything(),
    );
    h.f.detectChanges();
    expect(el(h.f, 'banner-on')).not.toBeNull();
    await h.c.hideBanner();
    expect(h.c.$bannerOn()).toBe(false);
    h.banners.set.mockRejectedValueOnce(new Error('x'));
    expect(await h.c.showBanner()).toBe(false);
    expect(h.c.$problem()).toContain('could not be shown');
    h.banners.set.mockRejectedValueOnce(new Error('x'));
    await h.c.hideBanner();
    expect(h.c.$problem()).toContain('could not be hidden');
  });
  it('explains an empty list and a failed load; no lower third off air', async () => {
    const h = mount(false);
    h.source.list.mockResolvedValueOnce([]);
    await h.c.load();
    h.f.detectChanges();
    expect(el(h.f, 'no-captions')).not.toBeNull();
    expect(el(h.f, 'banner-title')).toBeNull();
    h.source.list.mockRejectedValueOnce(new Error('x'));
    await h.c.load();
    expect(h.c.$problem()).toContain('could not be loaded');
    h.c.$busy.set(true);
    expect(await h.c.applyNow(base)).toBe(false);
  });
});
