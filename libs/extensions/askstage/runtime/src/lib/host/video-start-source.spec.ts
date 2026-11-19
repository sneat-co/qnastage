import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { Observable, of, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlannedShow } from '../planning/planning-api';
import {
  GoLiveRefused,
  VideoStartSource,
  UNKNOWN_VIDEO_START,
} from './video-start-source';
import { HttpErrorResponse } from '@angular/common/http';
const show = {
  id: 'internal-show',
  spaceID: 'internal-space',
  code: 'rc8zf4',
} as PlannedShow;
function mount() {
  const api = {
    get: vi.fn().mockReturnValue(of({ show })),
    post: vi.fn().mockReturnValue(of({ show })),
  };
  TestBed.configureTestingModule({
    providers: [VideoStartSource, { provide: SneatApiService, useValue: api }],
  });
  return {
    api,
    source: TestBed.inject(VideoStartSource),
    controller: new AbortController(),
  };
}
afterEach(() => TestBed.resetTestingModule());
describe('Video Start transport', () => {
  it('uses the existing organizer lookup and exact write body with unauthorized retry disabled', async () => {
    const { api, source, controller } = mount();
    await expect(source.resolve(show.code, controller.signal)).resolves.toEqual(
      show,
    );
    expect(api.get.mock.calls[0][0]).toBe('askstage/show_by_code');
    expect(api.get.mock.calls[0][1].get('code')).toBe(show.code);
    await source.start(
      show,
      { url: 'rtmps://example.test/live', key: ' key with spaces ' },
      controller.signal,
    );
    expect(api.post).toHaveBeenCalledExactlyOnceWith(
      'askstage/start_video_show',
      {
        spaceID: show.spaceID,
        showID: show.id,
        target: { url: 'rtmps://example.test/live', key: ' key with spaces ' },
      },
      { retryUnauthorizedOnce: false },
    );
  });
  it('posts both transient destinations together without automatic retry', async () => {
    const { api, source, controller } = mount();
    const target = {
      url: 'rtmps://first.example.test/live',
      key: 'synthetic1',
    };
    const secondTarget = {
      url: 'rtmps://second.example.test/live',
      key: 'synthetic2',
    };
    await source.start(show, target, controller.signal, secondTarget);
    expect(api.post).toHaveBeenCalledExactlyOnceWith(
      'askstage/start_video_show',
      { spaceID: show.spaceID, showID: show.id, target, secondTarget },
      { retryUnauthorizedOnce: false },
    );
  });
  it('does not call transport for an already-aborted context', async () => {
    const h = mount();
    h.controller.abort();
    await expect(
      h.source.start(
        show,
        { url: 'private', key: 'secret' },
        h.controller.signal,
      ),
    ).rejects.toThrow(UNKNOWN_VIDEO_START);
    await expect(
      h.source.resolve(show.code, h.controller.signal),
    ).rejects.toThrow('cancelled');
    expect(h.api.post).not.toHaveBeenCalled();
    expect(h.api.get).not.toHaveBeenCalled();
  });
  it('unsubscribes a pending transport and never retries it', async () => {
    const h = mount();
    const stopped = vi.fn();
    h.api.post.mockReturnValue(new Observable(() => stopped));
    const request = h.source.start(
      show,
      { url: 'private', key: 'secret' },
      h.controller.signal,
    );
    h.controller.abort();
    await expect(request).rejects.toThrow(UNKNOWN_VIDEO_START);
    expect(stopped).toHaveBeenCalledOnce();
    expect(h.api.post).toHaveBeenCalledOnce();
  });
  it('replaces raw credentials in transport errors with fixed product text', async () => {
    const h = mount();
    const secret = 'rtmps://private.test/secret-key';
    h.api.post.mockReturnValue(throwError(() => new Error(secret)));
    h.api.get.mockReturnValue(throwError(() => new Error(secret)));
    await expect(
      h.source.start(
        show,
        { url: secret, key: 'secret-key' },
        h.controller.signal,
      ),
    ).rejects.toThrow(UNKNOWN_VIDEO_START);
    await expect(
      h.source.resolve(show.code, h.controller.signal),
    ).rejects.toThrow('Only the organiser');
    expect(h.api.post).toHaveBeenCalledOnce();
  });
});

describe('Video Start without a target', () => {
  it('omits target from the body', async () => {
    const { api, source, controller } = mount();
    await source.start(show, undefined, controller.signal);
    expect(api.post.mock.calls[0][1]).toEqual({
      spaceID: show.spaceID,
      showID: show.id,
    });
    expect('target' in api.post.mock.calls[0][1]).toBe(false);
  });
  it('words a full free-demo pool with the time it frees, in our own text', async () => {
    const { api, source, controller } = mount();
    api.post.mockReturnValue(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 409,
            error: {
              error: {
                code: 'demo_pool_full',
                message: 'server text',
                nextFreeAt: '2026-11-19T16:20:00Z',
              },
            },
          }),
      ),
    );
    const err = await source
      .start(show, undefined, controller.signal)
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(GoLiveRefused);
    expect((err as Error).message).toContain('free demos are taken');
    expect((err as Error).message).toContain('The next one frees at');
    expect((err as Error).message).not.toContain('server text');
  });
  it('words an account that used its free demo', async () => {
    const { api, source, controller } = mount();
    api.post.mockReturnValue(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 409,
            error: { error: { code: 'demo_account_used' } },
          }),
      ),
    );
    const err = await source
      .start(show, undefined, controller.signal)
      .catch((e: unknown) => e);
    expect((err as Error).message).toContain('used its free demo');
  });
});
