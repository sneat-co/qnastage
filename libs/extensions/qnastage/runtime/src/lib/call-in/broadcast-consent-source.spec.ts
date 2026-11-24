import { HttpParams } from '@angular/common/http';
import { Injector } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { Observable, of } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { SneatBroadcastConsentSource } from './broadcast-consent-source';

describe('QnAStage own broadcast consent HTTP', () => {
  it('sends only the show code on the authenticated read and withdrawal paths', async () => {
    const consent = { consent: 'yes' };
    const withdrawal = {
      consent: 'withdrawn',
      cleanup: { scope: 'current_call_in', state: 'superseded' },
    };
    const get = vi.fn<
      (route: string, params: HttpParams) => Observable<typeof consent>
    >(() => of(consent));
    const post = vi.fn(() => of(withdrawal));
    const source = Injector.create({
      providers: [
        { provide: SneatApiService, useValue: { get, post } },
        SneatBroadcastConsentSource,
      ],
    }).get(SneatBroadcastConsentSource);
    const { signal } = new AbortController();

    await expect(source.read('k7f2xm', signal)).resolves.toStrictEqual(consent);
    expect(
      get.mock.calls.map(([route, params]) => [route, params.toString()]),
    ).toEqual([['qnastage/my_broadcast_consent', 'code=k7f2xm']]);
    await expect(source.withdraw('k7f2xm', signal)).resolves.toStrictEqual(
      withdrawal,
    );
    expect(post.mock.calls).toEqual([
      ['qnastage/withdraw_broadcast_consent', { code: 'k7f2xm' }],
    ]);
  });

  it('blocks a pre-aborted read and unsubscribes from an active withdrawal', async () => {
    const unsubscribed = vi.fn();
    const get = vi.fn();
    const post = vi.fn(() => new Observable(() => unsubscribed));
    const source = Injector.create({
      providers: [
        { provide: SneatApiService, useValue: { get, post } },
        SneatBroadcastConsentSource,
      ],
    }).get(SneatBroadcastConsentSource);
    const dead = new AbortController();
    dead.abort();
    await expect(source.read('k7f2xm', dead.signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    expect(get).not.toHaveBeenCalled();

    const active = new AbortController();
    const outcome = expect(
      source.withdraw('k7f2xm', active.signal),
    ).rejects.toThrow();
    active.abort();
    await outcome;
    expect(unsubscribed).toHaveBeenCalledTimes(1);
  });

  it('bounds a missing write receipt without resending', async () => {
    vi.useFakeTimers();
    try {
      const unsubscribe = vi.fn();
      const post = vi.fn(() => new Observable(() => unsubscribe));
      const source = Injector.create({
        providers: [
          { provide: SneatApiService, useValue: { post } },
          SneatBroadcastConsentSource,
        ],
      }).get(SneatBroadcastConsentSource);
      const { signal } = new AbortController();
      const outcome = expect(
        source.withdraw('k7f2xm', signal),
      ).rejects.toMatchObject({ name: 'TimeoutError' });
      await vi.advanceTimersByTimeAsync(12000);
      await outcome;
      expect(post).toHaveBeenCalledTimes(1);
      expect(unsubscribe).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });
});
