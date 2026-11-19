import { afterEach, describe, expect, it, vi } from 'vitest';
import { HttpErrorResponse } from '@angular/common/http';
import { createShowRoomEntry } from './show-room-entry';

const pass = () => ({
  outcome: 'admitted' as const,
  token: 'private-credential',
  roomURL: 'https://example.daily.co/staff-room',
  expiresAt: new Date(Date.now() + 60_000).toISOString(),
});

afterEach(() => vi.useRealTimers());

describe('AskStage shared room entry', () => {
  it('requests only on Join, uses public code, and obtains a fresh pass on reconnect', async () => {
    const enter = vi.fn().mockResolvedValue(pass());
    const request = createShowRoomEntry({ enter }, 'rc8zf4');
    expect(enter).not.toHaveBeenCalled();
    const signal = new AbortController().signal;
    expect(await request(signal)).toEqual({
      credential: 'private-credential',
      roomUrl: 'https://example.daily.co/staff-room',
    });
    await request(signal);
    expect(enter.mock.calls[0][0]).toEqual({
      code: 'rc8zf4',
      requestID: expect.any(String),
    });
    expect(enter.mock.calls[1][0].requestID).not.toBe(
      enter.mock.calls[0][0].requestID,
    );
    expect(enter.mock.calls[0][1]).toBe(signal);
  });

  it('does not retry pending admission automatically and respects its delay on the next press', async () => {
    vi.useFakeTimers();
    const enter = vi
      .fn()
      .mockResolvedValueOnce({ outcome: 'pending', retryAfter: 2 })
      .mockResolvedValue(pass());
    const request = createShowRoomEntry({ enter }, 'rc8zf4');
    const signal = new AbortController().signal;
    await expect(request(signal)).rejects.toMatchObject({
      reason: 'entry-refused',
      retryable: true,
    });
    expect(enter).toHaveBeenCalledTimes(1);
    const retry = request(signal);
    await vi.advanceTimersByTimeAsync(1999);
    expect(enter).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    await expect(retry).resolves.toHaveProperty(
      'credential',
      'private-credential',
    );
    expect(enter).toHaveBeenCalledTimes(2);
  });

  it('cancels a pending wait without another admission call', async () => {
    vi.useFakeTimers();
    const enter = vi
      .fn()
      .mockResolvedValue({ outcome: 'pending', retryAfter: 60 });
    const request = createShowRoomEntry({ enter }, 'rc8zf4');
    await expect(request(new AbortController().signal)).rejects.toMatchObject({
      reason: 'entry-refused',
    });
    const ac = new AbortController();
    const rejected = expect(request(ac.signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    ac.abort();
    await rejected;
    await vi.advanceTimersByTimeAsync(60_000);
    expect(enter).toHaveBeenCalledTimes(1);
  });

  it('rechecks the current scope before sending a delayed retry', async () => {
    vi.useFakeTimers();
    const enter = vi
      .fn()
      .mockResolvedValueOnce({ outcome: 'pending', retryAfter: 2 })
      .mockResolvedValue(pass());
    let current = true;
    const request = createShowRoomEntry({ enter }, 'rc8zf4', () => current);
    const signal = new AbortController().signal;
    await expect(request(signal)).rejects.toMatchObject({
      reason: 'entry-refused',
    });
    const retry = expect(request(signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    current = false;
    await vi.advanceTimersByTimeAsync(2000);
    await retry;
    expect(signal.aborted).toBe(false);
    expect(enter).toHaveBeenCalledTimes(1);
  });

  it('discards a late pass after cancellation and never joins a pre-cancelled request', async () => {
    let resolve!: (value: ReturnType<typeof pass>) => void;
    const enter = vi.fn(
      () =>
        new Promise<ReturnType<typeof pass>>((r) => {
          resolve = r;
        }),
    );
    const request = createShowRoomEntry({ enter }, 'rc8zf4');
    const ac = new AbortController();
    const promise = request(ac.signal);
    await Promise.resolve();
    ac.abort();
    resolve(pass());
    await expect(promise).rejects.toMatchObject({ name: 'AbortError' });
    await expect(request(ac.signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    expect(enter).toHaveBeenCalledTimes(1);
  });

  it.each([
    'not_found',
    'cancelled',
    'ended',
    'private-credential',
    'x'.repeat(64),
    '😀'.repeat(16),
  ])('renders refusal %s without echoing provider data', async (reason) => {
    const request = createShowRoomEntry(
      { enter: vi.fn().mockResolvedValue({ outcome: 'refused', reason }) },
      'rc8zf4',
    );
    await expect(request(new AbortController().signal)).rejects.toMatchObject({
      reason: 'entry-refused',
      retryable: false,
    });
    await request(new AbortController().signal).catch((e) =>
      expect(e.message).not.toContain('private-credential'),
    );
  });

  it.each([401, 403, 404, 503])(
    'sanitizes HTTP %s and preserves a useful next action',
    async (status) => {
      const request = createShowRoomEntry(
        {
          enter: vi
            .fn()
            .mockRejectedValue(
              new HttpErrorResponse({ status, error: 'private-credential' }),
            ),
        },
        'rc8zf4',
      );
      await expect(request(new AbortController().signal)).rejects.toMatchObject(
        {
          message: expect.not.stringContaining('private-credential'),
          retryable: status === 503,
        },
      );
    },
  );

  it.each([
    { ...pass(), expiresAt: '2000-01-01T00:00:00Z' },
    { ...pass(), expiresAt: 'invalid' },
    { ...pass(), reason: 'forbidden' },
    { ...pass(), retryAfter: 2 },
    { ...pass(), retryAfter: 0 },
    { outcome: 'pending', token: 'private-credential' },
    { outcome: 'pending', reason: 'forbidden' },
    { outcome: 'pending', roomURL: 'https://example.daily.co/room' },
    { outcome: 'pending', expiresAt: pass().expiresAt },
    { outcome: 'pending', retryAfter: null },
    { outcome: 'refused', reason: 'forbidden', token: 'private-credential' },
    { outcome: 'refused', reason: 'forbidden', retryAfter: 1 },
    { outcome: 'refused' },
    { outcome: 'refused', reason: '' },
    { outcome: 'refused', reason: 'x'.repeat(65) },
    { outcome: 'refused', reason: '😀'.repeat(17) },
    {
      outcome: 'refused',
      reason: 'forbidden',
      roomURL: 'https://example.daily.co/room',
    },
    { outcome: 'refused', reason: 'forbidden', expiresAt: pass().expiresAt },
    { ...pass(), token: '' },
    { ...pass(), roomURL: '' },
    { outcome: 'pending', retryAfter: 61 },
    { outcome: 'pending', retryAfter: -1 },
    { outcome: 'unexpected' },
    null,
  ])('fails closed for a malformed or expired pass', async (answer) => {
    const request = createShowRoomEntry(
      { enter: vi.fn().mockResolvedValue(answer) },
      'rc8zf4',
    );
    await expect(request(new AbortController().signal)).rejects.toMatchObject({
      reason: 'provider-unavailable',
    });
  });
});

describe('a viewer entering a show with no stream', () => {
  it('says the show is private when the room refuses', async () => {
    const enter = vi
      .fn()
      .mockResolvedValue({ outcome: 'refused', reason: 'forbidden' });
    const request = createShowRoomEntry(
      { enter },
      'rc8zf4',
      undefined,
      { at: 0 },
      true,
    );
    await expect(request(new AbortController().signal)).rejects.toMatchObject({
      reason: 'entry-refused',
      message: 'This show is private.',
    });
  });
  it('says the same for a 403 and keeps "over" for an ended show', async () => {
    const denied = vi
      .fn()
      .mockRejectedValue(new HttpErrorResponse({ status: 403 }));
    await expect(
      createShowRoomEntry(
        { enter: denied },
        'rc8zf4',
        undefined,
        { at: 0 },
        true,
      )(new AbortController().signal),
    ).rejects.toMatchObject({
      message: 'This show is private.',
    });
    const ended = vi
      .fn()
      .mockResolvedValue({ outcome: 'refused', reason: 'ended' });
    await expect(
      createShowRoomEntry(
        { enter: ended },
        'rc8zf4',
        undefined,
        { at: 0 },
        true,
      )(new AbortController().signal),
    ).rejects.toMatchObject({
      message: 'This show is over. Return to the dashboard.',
    });
  });
});

describe('free demo room entry', () => {
  const run = (enter: ReturnType<typeof vi.fn>) =>
    createShowRoomEntry(
      { enter: enter as never },
      'rc8zf4',
    )(new AbortController().signal);
  it('shows the host the next free time when the pool is full', async () => {
    const enter = vi.fn().mockRejectedValue(
      new HttpErrorResponse({
        status: 409,
        error: {
          error: {
            code: 'demo_pool_full',
            nextFreeAt: '2026-11-19T16:20:00Z',
          },
        },
      }),
    );
    await expect(run(enter)).rejects.toMatchObject({
      reason: 'entry-refused',
      retryable: false,
      message: expect.stringContaining('The next one frees at'),
    });
  });
  it('tells a host whose account used its free demo', async () => {
    const enter = vi.fn().mockRejectedValue(
      new HttpErrorResponse({
        status: 409,
        error: { error: { code: 'demo_account_used' } },
      }),
    );
    await expect(run(enter)).rejects.toMatchObject({
      message: expect.stringContaining('used its free demo'),
    });
  });
  it('tells a guest the host has not opened the room, as a refusal or a 409', async () => {
    const refused = vi
      .fn()
      .mockResolvedValue({ outcome: 'refused', reason: 'room_not_open' });
    await expect(run(refused)).rejects.toMatchObject({
      message: 'The host hasn’t opened this demo room yet.',
    });
    const conflict = vi.fn().mockRejectedValue(
      new HttpErrorResponse({
        status: 409,
        error: { error: { code: 'room_not_open' } },
      }),
    );
    await expect(run(conflict)).rejects.toMatchObject({
      message: 'The host hasn’t opened this demo room yet.',
    });
  });
});
