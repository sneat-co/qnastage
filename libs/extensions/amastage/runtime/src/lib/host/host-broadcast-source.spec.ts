import { HttpParams } from '@angular/common/http';
import { Injector } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { Observable, of } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { SneatHostBroadcastSource } from './host-broadcast-source';

describe('private self-only host stage HTTP', () => {
  it('uses the exact show query and affirmative body with 401 replay disabled', async () => {
    const body = {
      code: 'rc8zf4',
      wording: 'synthetic-v1',
      token: 'hb1-' + '1'.repeat(64),
      affirmative: true as const,
    };
    const get = vi.fn<
      (route: string, params: HttpParams) => Observable<unknown>
    >(() => of({}));
    const post = vi.fn(() => of({ consent: 'yes', selected: true }));
    const source = Injector.create({
      providers: [
        { provide: SneatApiService, useValue: { get, post } },
        SneatHostBroadcastSource,
      ],
    }).get(SneatHostBroadcastSource);
    const { signal } = new AbortController();
    await source.status(body.code, signal);
    expect(
      get.mock.calls.map(([route, params]) => [route, params.toString()]),
    ).toEqual([['amastage/host_broadcast_status', 'code=rc8zf4']]);
    const rejected = { ...body, affirmative: false } as unknown as typeof body;
    await expect(source.enter(rejected, signal)).rejects.toThrow(
      'consent was not confirmed',
    );
    expect(post).not.toHaveBeenCalled();
    const extra = { ...body, uid: 'not-sent' };
    await expect(source.enter(extra, signal)).resolves.toStrictEqual({
      consent: 'yes',
      selected: true,
    });
    expect(post.mock.calls).toEqual([
      ['amastage/host_broadcast_enter', body, { retryUnauthorizedOnce: false }],
    ]);
  });

  it('does not send on pre-aborted authority and tears down a pending subscription', async () => {
    const unsubscribe = vi.fn();
    const post = vi.fn(() => new Observable(() => unsubscribe));
    const source = Injector.create({
      providers: [
        { provide: SneatApiService, useValue: { post } },
        SneatHostBroadcastSource,
      ],
    }).get(SneatHostBroadcastSource);
    const body = {
      code: 'rc8zf4',
      wording: 'synthetic-v1',
      token: 'hb1-' + '1'.repeat(64),
      affirmative: true as const,
    };
    const aborted = new AbortController();
    aborted.abort();
    await expect(source.enter(body, aborted.signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    expect(post).not.toHaveBeenCalled();
    const pending = new AbortController();
    const result = expect(source.enter(body, pending.signal)).rejects.toThrow();
    pending.abort();
    await result;
    expect(post).toHaveBeenCalledTimes(1);
    expect(unsubscribe).toHaveBeenCalledTimes(1);
  });
});
