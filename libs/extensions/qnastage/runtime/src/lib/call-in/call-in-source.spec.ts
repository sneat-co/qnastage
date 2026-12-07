import { Injector } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { Observable, of } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import {
  SneatCallInPromptSource,
  type CallInPromptAnswer,
} from './call-in-prompt-source';
import {
  SneatCallInTurnSource,
  type CallInTurnAnswer,
} from './call-in-turn-source';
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
        'backend/api4qnastage/testdata/contract',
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
    expect(post.mock.calls).toEqual([['qnastage/offer_call_in', body]]);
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
      ['qnastage/my_call_in', 'code=k7f2xm'],
      ['qnastage/host/k7f2xm/call_in_offers', ''],
      ['qnastage/host/k7f2xm/call_in_offers', 'after=' + status.questionID],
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

describe('frozen AskStage call-in invitation HTTP', () => {
  it('matches all four private Go goldens and sends only signed-in contract fields', async () => {
    const invitation = golden('prompt_call_in');
    const extension = golden('extend_call_in_prompt');
    const own = golden('my_call_in_prompt');
    const host = golden('call_in_prompt');
    const base = {
      questionID: status.questionID,
      promptID: 'prompt-one',
      expiresAt: '2026-11-20T18:00:34.4Z',
      extended: false,
      expired: false,
    };
    const extended = {
      ...base,
      expiresAt: '2026-11-20T18:01:04.4Z',
      extended: true,
    };
    const expected = [
      { serverTime: '2026-11-20T18:00:04.4Z', stageRev: 1, prompt: base },
      { serverTime: '2026-11-20T18:00:06.6Z', stageRev: 2, prompt: extended },
      { serverTime: '2026-11-20T18:00:05.5Z', stageRev: 1, prompt: base },
      { serverTime: '2026-11-20T18:00:07.7Z', stageRev: 2, prompt: extended },
    ] satisfies CallInPromptAnswer[];
    expect([invitation, extension, own, host]).toStrictEqual(expected);
    const post = vi
      .fn()
      .mockReturnValueOnce(of(invitation))
      .mockReturnValueOnce(of(extension));
    const get = vi
      .fn()
      .mockReturnValueOnce(of(own))
      .mockReturnValueOnce(of(host));
    const source = Injector.create({
      providers: [
        { provide: SneatApiService, useValue: { post, get } },
        SneatCallInPromptSource,
      ],
    }).get(SneatCallInPromptSource);
    const { signal } = new AbortController();
    const body = {
      code: 'k7f2xm',
      questionID: base.questionID,
      promptID: base.promptID,
      rev: 0,
    };
    const supplied = {
      ...body,
      userID: 'wrong',
      role: 'host',
      requestID: 'wrong',
      extended: true,
      expiresAt: 'wrong',
    };
    await expect(source.send('host', supplied, signal)).resolves.toStrictEqual(
      expected[0],
    );
    await expect(
      source.send('caller', { ...supplied, rev: 1 }, signal),
    ).resolves.toStrictEqual(expected[1]);
    expect(post.mock.calls).toStrictEqual([
      ['qnastage/prompt_call_in', body],
      ['qnastage/extend_call_in_prompt', { ...body, rev: 1 }],
    ]);
    await expect(
      source.read('caller', 'k7f2xm', signal),
    ).resolves.toStrictEqual(expected[2]);
    await expect(source.read('host', 'k7f2xm', signal)).resolves.toStrictEqual(
      expected[3],
    );
    expect(
      get.mock.calls.map(([route, params]) => [route, params.toString()]),
    ).toStrictEqual([
      ['qnastage/my_call_in_prompt', 'code=k7f2xm'],
      ['qnastage/host/k7f2xm/call_in_prompt', ''],
    ]);
  });

  it('does not start an aborted mutation and unsubscribes from a private read', async () => {
    const unsubscribe = vi.fn();
    const post = vi.fn();
    const get = vi.fn(() => new Observable(() => unsubscribe));
    const source = Injector.create({
      providers: [
        { provide: SneatApiService, useValue: { post, get } },
        SneatCallInPromptSource,
      ],
    }).get(SneatCallInPromptSource);
    const done = new AbortController();
    done.abort();
    await expect(
      source.send(
        'caller',
        {
          code: 'k7f2xm',
          questionID: status.questionID,
          promptID: 'synthetic',
          rev: 2,
        },
        done.signal,
      ),
    ).rejects.toMatchObject({ name: 'AbortError' });
    expect(post).not.toHaveBeenCalled();
    const running = new AbortController();
    const result = expect(
      source.read('host', 'k7f2xm', running.signal),
    ).rejects.toThrow();
    running.abort();
    await result;
    expect(unsubscribe).toHaveBeenCalledTimes(1);
  });
});

describe('frozen AskStage call-in turn HTTP', () => {
  it('matches the five private Go goldens and sends only the approved revision and invitation identity', async () => {
    const accept = golden('accept_call_in');
    const stop = golden('stop_call_in');
    const leave = golden('leave_call_in');
    const own = golden('my_call_in_turn');
    const host = golden('call_in_turn');
    const turn = {
      questionID: status.questionID,
      promptID: 'prompt-one',
      endsAt: '2026-11-20T18:02:05.5Z',
      expired: false,
    };
    const expected = [
      { serverTime: '2026-11-20T18:00:05.5Z', stageRev: 2, turn },
      { serverTime: '2026-11-20T18:00:06.6Z', stageRev: 3, turn: null },
      { serverTime: '2026-11-20T18:00:08.8Z', stageRev: 3, turn: null },
      { serverTime: '2026-11-20T18:00:06.6Z', stageRev: 2, turn },
      { serverTime: '2026-11-20T18:00:07.7Z', stageRev: 2, turn },
    ] satisfies CallInTurnAnswer[];
    expect([accept, stop, leave, own, host]).toStrictEqual(expected);
    const post = vi
      .fn()
      .mockReturnValueOnce(of(accept))
      .mockReturnValueOnce(of(stop))
      .mockReturnValueOnce(of(leave));
    const get = vi
      .fn()
      .mockReturnValueOnce(of(own))
      .mockReturnValueOnce(of(host));
    const source = Injector.create({
      providers: [
        { provide: SneatApiService, useValue: { post, get } },
        SneatCallInTurnSource,
      ],
    }).get(SneatCallInTurnSource);
    const { signal } = new AbortController();
    const body = {
      code: 'k7f2xm',
      questionID: turn.questionID,
      promptID: turn.promptID,
      rev: 1,
    };
    const supplied = {
      ...body,
      userID: 'ignored',
      role: 'ignored',
      endsAt: 'ignored',
    };
    await expect(
      source.send('accept', supplied, signal),
    ).resolves.toStrictEqual(expected[0]);
    await expect(
      source.send('stop', { ...supplied, rev: 2 }, signal),
    ).resolves.toStrictEqual(expected[1]);
    await expect(
      source.send('leave', { ...supplied, rev: 2 }, signal),
    ).resolves.toStrictEqual(expected[2]);
    expect(post.mock.calls).toStrictEqual([
      ['qnastage/accept_call_in', body],
      ['qnastage/stop_call_in', { ...body, rev: 2 }],
      ['qnastage/leave_call_in', { ...body, rev: 2 }],
    ]);
    await expect(
      source.read('caller', 'k7f2xm', signal),
    ).resolves.toStrictEqual(expected[3]);
    await expect(source.read('host', 'k7f2xm', signal)).resolves.toStrictEqual(
      expected[4],
    );
    expect(
      get.mock.calls.map(([route, params]) => [route, params.toString()]),
    ).toStrictEqual([
      ['qnastage/my_call_in_turn', 'code=k7f2xm'],
      ['qnastage/host/k7f2xm/call_in_turn', ''],
    ]);
  });
});
