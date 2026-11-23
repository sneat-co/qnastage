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
    expect(api.get.mock.calls[0][0]).toBe('amastage/show_by_code');
    expect(api.get.mock.calls[0][1].get('code')).toBe(show.code);
    await source.start(
      show,
      { url: 'rtmps://example.test/live', key: ' key with spaces ' },
      controller.signal,
    );
    expect(api.post).toHaveBeenCalledExactlyOnceWith(
      'amastage/start_video_show',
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
      'amastage/start_video_show',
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
  it('tells the host to open the demo room first when Go live answers room_not_open', async () => {
    const { api, source, controller } = mount();
    api.post.mockReturnValue(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 409,
            error: { error: { code: 'room_not_open', message: 'server text' } },
          }),
      ),
    );
    const err = await source
      .start(show, undefined, controller.signal)
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(GoLiveRefused);
    expect((err as GoLiveRefused).roomNotOpen).toBe(true);
    expect((err as Error).message).toBe('Open the demo room first');
  });
  it('keeps the unknown-outcome text for every other refusal', async () => {
    const { api, source, controller } = mount();
    api.post.mockReturnValue(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 409,
            error: { error: { code: 'demo_pool_full' } },
          }),
      ),
    );
    await expect(
      source.start(show, undefined, controller.signal),
    ).rejects.toThrow(UNKNOWN_VIDEO_START);
  });
});

describe('Video Start picture', () => {
  it('reads the go-live picker for the show Space', async () => {
    const { api, source, controller } = mount();
    const answer = { channels: [], presets: [] };
    api.get.mockReturnValue(of(answer));
    await expect(
      source.channels('internal-space', controller.signal),
    ).resolves.toEqual(answer);
    expect(api.get.mock.calls[0][0]).toBe('amastage/stream_channels');
    expect(api.get.mock.calls[0][1].get('spaceID')).toBe('internal-space');
  });
  it('sends saved destination IDs, vertical and the background, never a key', async () => {
    const { api, source, controller } = mount();
    await source.start(show, undefined, controller.signal, undefined, {
      channel: { platform: 'youtube', channelID: 'UCa1' },
      destinationIDs: ['d1', 'v1'],
      vertical: true,
      background: { backgroundID: 'bg_k2Pz' },
    });
    expect(api.post.mock.calls[0][1]).toEqual({
      spaceID: show.spaceID,
      showID: show.id,
      channel: { platform: 'youtube', channelID: 'UCa1' },
      destinationIDs: ['d1', 'v1'],
      vertical: true,
      background: { backgroundID: 'bg_k2Pz' },
    });
  });
  it('sends a pasted vertical destination with the pasted target', async () => {
    const { api, source, controller } = mount();
    const target = { url: 'rtmps://a.test/live', key: 'k1' };
    await source.start(show, target, controller.signal, undefined, {
      vertical: true,
      verticalTarget: { url: 'rtmps://a.test/live', key: 'k2' },
      destinationIDs: [],
      background: { preset: 'coral-calm' },
    });
    expect(api.post.mock.calls[0][1]).toEqual({
      spaceID: show.spaceID,
      showID: show.id,
      target,
      verticalTarget: { url: 'rtmps://a.test/live', key: 'k2' },
      vertical: true,
      background: { preset: 'coral-calm' },
    });
  });
  it.each([
    ['channel_not_linked', 'not linked here', false],
    ['channel_not_found', 'no longer exists', false],
    ['channel_forbidden', 'Ask its owner', false],
    ['stream_key_unreadable', 'Paste it again', true],
    ['vertical_destination_missing', 'also stream vertical', false],
  ])('shows fixed text for %s', async (code, text, unreadable) => {
    const { api, source, controller } = mount();
    api.post.mockReturnValue(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 409,
            error: { error: { code, message: 'server text' } },
          }),
      ),
    );
    const err = (await source
      .start(show, undefined, controller.signal)
      .catch((e: unknown) => e)) as GoLiveRefused;
    expect(err).toBeInstanceOf(GoLiveRefused);
    expect(err.message).toContain(text);
    expect(err.keyUnreadable).toBe(unreadable);
    expect(err.roomNotOpen).toBe(false);
  });
});
