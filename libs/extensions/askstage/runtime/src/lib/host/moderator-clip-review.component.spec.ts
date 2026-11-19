import { TestBed } from '@angular/core/testing';
import { SneatApiAuthTokenBridge, SneatApiBaseUrl } from '@sneat/api';
import { of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { HostBoardService } from './host-board.service';
import { ModeratorClipReviewComponent } from './moderator-clip-review.component';
import type { WaitingVideo } from './host-source';

const video: WaitingVideo = {
  seconds: 3,
  textSource: 'viewer',
  aiText: 'Earlier wording',
  clipTag: '"clip-A"',
  stillTag: '"still-A"',
};

function response(jpg: boolean, headers: Record<string, string> = {}) {
  return new Response(new Uint8Array([1, 2, 3]), {
    headers: {
      ETag: jpg ? video.stillTag : video.clipTag,
      'Content-Type': jpg ? 'image/jpeg' : 'video/mp4',
      'Cache-Control': 'private, no-store',
      ...headers,
    },
  });
}
function mount(metadata: unknown = video) {
  const staff = { command: vi.fn().mockResolvedValue(true), read: vi.fn() };
  const fetcher = vi.fn(async (url: string) => response(url.endsWith('.jpg')));
  vi.stubGlobal('fetch', fetcher);
  const create = vi
    .fn()
    .mockReturnValueOnce('blob:clip')
    .mockReturnValueOnce('blob:still');
  const revoke = vi.fn();
  vi.stubGlobal(
    'URL',
    class extends URL {
      static override createObjectURL = create;
      static override revokeObjectURL = revoke;
    },
  );
  TestBed.configureTestingModule({
    imports: [ModeratorClipReviewComponent],
    providers: [
      { provide: HostBoardService, useValue: staff },
      {
        provide: SneatApiAuthTokenBridge,
        useValue: { resolvedToken: () => of('fixture') },
      },
      { provide: SneatApiBaseUrl, useValue: 'https://fixture.invalid/v0/' },
    ],
  });
  const f = TestBed.createComponent(ModeratorClipReviewComponent);
  let authorized = true;
  for (const [key, value] of Object.entries({
    code: 'xjgcx2',
    reviewKey: 'scope',
    current: () => authorized,
    disabled: false,
    question: {
      id: 'q_demo',
      text: 'Current wording',
      submittedAt: '',
      name: 'A',
      video: metadata,
    },
  }))
    f.componentRef.setInput(key, value);
  f.detectChanges();
  const el = f.nativeElement as HTMLElement;
  function button(text: string) {
    return Array.from(el.querySelectorAll('ion-button')).find(
      (b) => b.textContent.trim() === text,
    );
  }
  async function open() {
    button('Review video')?.click();
    await new Promise((r) => setTimeout(r, 0));
    f.detectChanges();
  }
  return {
    f,
    el,
    button,
    open,
    staff,
    fetcher,
    create,
    revoke,
    lose: () => {
      authorized = false;
    },
  };
}
afterEach(() => {
  TestBed.resetTestingModule();
  vi.unstubAllGlobals();
});
describe('private moderator video review', () => {
  it('loads only after request, binds approval to both displayed file versions, and releases both URLs', async () => {
    const h = mount();
    expect(h.fetcher).not.toHaveBeenCalled();
    await h.open();
    expect(h.el.textContent).toContain('Earlier wording');
    expect(h.fetcher).toHaveBeenCalledWith(
      'https://fixture.invalid/v0/askstage/clip/xjgcx2/q_demo.mp4',
      expect.objectContaining({
        cache: 'no-store',
        redirect: 'error',
        headers: { Authorization: 'Bearer fixture' },
      }),
    );
    h.el.querySelector('video')?.dispatchEvent(new Event('loadeddata'));
    h.f.detectChanges();
    h.button('Approve video')?.click();
    expect(h.staff.command).not.toHaveBeenCalled();
    h.el.querySelector('img')?.dispatchEvent(new Event('load'));
    h.f.detectChanges();
    h.button('Approve video')?.click();
    expect(h.staff.command).toHaveBeenCalledExactlyOnceWith(
      'approve',
      'q_demo',
      { clipTag: video.clipTag, stillTag: video.stillTag },
    );
    expect(h.revoke.mock.calls).toEqual([['blob:clip'], ['blob:still']]);
  });
  it.each([
    null,
    { ...video, stillTag: '' },
    { ...video, clipTag: 'W/"old"' },
    { ...video, textSource: 'invalid' },
  ])(
    'withholds preview and approval for incomplete or ambiguous metadata',
    async (metadata) => {
      const h = mount(metadata);
      await h.open();
      expect(h.button('Approve video')).toBeUndefined();
      expect(h.fetcher).not.toHaveBeenCalled();
    },
  );
  it.each<Record<string, string>>([
    { ETag: '"changed"' },
    { ETag: '' },
    { 'Content-Type': 'text/html' },
    { 'Cache-Control': 'public, max-age=60' },
  ])('refuses unverified private bytes', async (headers) => {
    const h = mount();
    h.fetcher.mockImplementation(async (url) =>
      response(url.endsWith('.jpg'), url.endsWith('.jpg') ? headers : {}),
    );
    await h.open();
    expect(h.el.textContent).toContain('could not be verified');
    expect(h.create).not.toHaveBeenCalled();
    expect(h.button('Approve video')).toBeUndefined();
    expect(h.staff.read).toHaveBeenCalled();
  });
  it('discards delayed reads after losing access', async () => {
    const h = mount();
    let release!: () => void;
    const wait = new Promise<void>((r) => {
      release = r;
    });
    h.fetcher.mockImplementation(async (url) => {
      await wait;
      return response(url.endsWith('.jpg'));
    });
    const opening = h.open();
    await vi.waitFor(() => expect(h.fetcher).toHaveBeenCalledTimes(2));
    h.lose();
    release();
    await opening;
    expect(h.create).not.toHaveBeenCalled();
    expect(h.staff.command).not.toHaveBeenCalled();
  });
});
