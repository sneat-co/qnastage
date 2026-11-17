import { Injector } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { Observable, of } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import {
  type CallInOffersPage,
  type CallInStatus,
  SneatCallInSource,
} from './call-in-source';

const status = {
  questionID: 'q_S5423gAJQKYd5XjTNB',
  requestID: 'offer-one',
  state: 'requested',
  eligible: true,
} satisfies CallInStatus;
const offers = {
  offers: [
    { ...status, text: 'Can I call in?', name: 'Viewer offer-question' },
  ],
} satisfies CallInOffersPage;

function golden(name: string): unknown {
  const { headers, body } = JSON.parse(
    readFileSync(
      join(
        process.cwd(),
        'backend/api4askstage/testdata/contract',
        name + '.json',
      ),
      'utf8',
    ),
  );
  expect(headers['Cache-Control']).toBe('private, no-store');
  return body;
}

describe('frozen AskStage call-in HTTP', () => {
  it('uses only the signed-in offer body and exact private query shapes', async () => {
    const offerBody = golden('offer_call_in');
    const ownBody = golden('my_call_in');
    const listBody = golden('call_in_offers');
    expect(offerBody).toStrictEqual(status);
    expect(ownBody).toStrictEqual({ callIn: status });
    expect(listBody).toStrictEqual(offers);
    const post = vi.fn(() => of(offerBody));
    const get = vi
      .fn()
      .mockReturnValueOnce(of(ownBody))
      .mockReturnValue(of(listBody));
    const source = Injector.create({
      providers: [
        { provide: SneatApiService, useValue: { post, get } },
        SneatCallInSource,
      ],
    }).get(SneatCallInSource);
    const body = {
      code: 'k7f2xm',
      questionID: status.questionID,
      requestID: status.requestID,
      wording: 'fixture-v1',
    };
    const { signal } = new AbortController();
    const supplied = { ...body, userID: 'wrong', role: 'host', text: 'wrong' };
    await expect(source.offer(supplied, signal)).resolves.toStrictEqual(status);
    expect(post.mock.calls).toEqual([['askstage/offer_call_in', body]]);
    await expect(source.own('k7f2xm', signal)).resolves.toStrictEqual({
      callIn: status,
    });
    await expect(
      source.offers('k7f2xm', undefined, signal),
    ).resolves.toStrictEqual(offers);
    await expect(
      source.offers('k7f2xm', status.questionID, signal),
    ).resolves.toStrictEqual(offers);
    expect(
      get.mock.calls.map(([route, params]) => [route, params.toString()]),
    ).toEqual([
      ['askstage/my_call_in', 'code=k7f2xm'],
      ['askstage/host/k7f2xm/call_in_offers', ''],
      ['askstage/host/k7f2xm/call_in_offers', 'after=' + status.questionID],
    ]);
  });

  it('does not call HTTP when already aborted and cancels an in-flight private read', async () => {
    const unsubscribe = vi.fn();
    const get = vi.fn(() => new Observable(() => unsubscribe));
    const source = Injector.create({
      providers: [
        { provide: SneatApiService, useValue: { get } },
        SneatCallInSource,
      ],
    }).get(SneatCallInSource);
    const done = new AbortController();
    done.abort();
    await expect(source.own('k7f2xm', done.signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    expect(get).not.toHaveBeenCalled();
    const running = new AbortController();
    const result = expect(
      source.own('k7f2xm', running.signal),
    ).rejects.toThrow();
    running.abort();
    await result;
    expect(unsubscribe).toHaveBeenCalledTimes(1);
  });
});
