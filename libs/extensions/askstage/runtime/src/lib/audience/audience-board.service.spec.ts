// @vitest-environment node
//
// AudienceBoardService: listener reconnection and fallback (review m5),
// state reset between shows (m7), the paused notice, and online wiring.

import { Injector, runInInjectionContext } from '@angular/core';
import { beforeEach, describe, expect, it } from 'vitest';
import type {
  ListAnswer,
  LiveAnswer,
  PageAnswer,
  StampAnswer,
} from '../board/board-answers';
import { FakeClock, flush, live } from '../board/board-fakes.testing';
import {
  AudienceBoardService,
  LISTENER_FALLBACK_MS,
  UPDATING_NOTICE_MS,
} from './audience-board.service';
import {
  ASKSTAGE_AUDIENCE_SOURCE,
  type AudienceSource,
  type StampDelivery,
} from './audience-source';

let clock: FakeClock;
let lists: number[];
let lives: { resolve(a: LiveAnswer): void; reject(e: unknown): void }[];
let onStamp: ((s: StampAnswer, d: StampDelivery) => void) | undefined;
let onError: ((e: unknown) => void) | undefined;
let svc: AudienceBoardService;

const stampOf = (v: number, removedAt = 0): StampAnswer => ({
  v,
  removedAt,
  state: 'live',
  submissions: 'open',
  mode: 'listen',
});

beforeEach(() => {
  clock = new FakeClock();
  clock.t = Date.parse('2026-11-18T19:00:00Z');
  lists = [];
  lives = [];
  onStamp = undefined;
  const source: AudienceSource = {
    board: () => ({
      live: () =>
        new Promise<LiveAnswer>((resolve, reject) =>
          lives.push({ resolve, reject }),
        ),
      list: (v) => {
        lists.push(v);
        return new Promise<ListAnswer>(() => undefined);
      },
      page: () => new Promise<PageAnswer>(() => undefined),
    }),
    watchStamp: (_id, s, e) => {
      onStamp = s;
      onError = e;
      return () => (onStamp = undefined);
    },
    submitQuestion: async () => ({ id: 'x' }),
    vote: async () => ({ voted: true }),
    withdrawQuestion: async () => ({ status: 'withdrawn' }),
    myQuestions: async () => ({ questions: [] }),
  };
  const injector = Injector.create({
    providers: [{ provide: ASKSTAGE_AUDIENCE_SOURCE, useValue: source }],
  });
  svc = runInInjectionContext(injector, () => new AudienceBoardService());
});

async function openListening() {
  svc.open('k7f2xm', clock);
  await clock.advance(0);
  lives[0].resolve(
    live(0, 0, { mode: 'listen', stampID: 'st1', pollSeconds: 5 }),
  );
  await flush();
}

describe('AudienceBoardService', () => {
  it('m5: a cached delivery shows the notice; the first fresh one counts as reconnecting and resends', async () => {
    await openListening();
    expect(onStamp).toBeDefined();
    onStamp?.(stampOf(0), { fromCache: true });
    expect(svc.$listenerStale()).toBe(true);
    expect(svc.$listPaused()).toBe(true);
    const before = lists.length;
    onStamp?.(stampOf(0), { fromCache: false });
    expect(lists.length).toBe(before + 1); // P5: outstanding list resent at once
    expect(svc.$listenerStale()).toBe(false);
    // Back to its own memory, then fresh again: another resend.
    onStamp?.(stampOf(0), { fromCache: true });
    onStamp?.(stampOf(0), { fromCache: false });
    expect(lists.length).toBe(before + 2);
  });

  it('m5: a listener that does not reach the database in 10 s is marked stale (poll-mode behaviour)', async () => {
    await openListening();
    await clock.advance(LISTENER_FALLBACK_MS);
    expect(svc.$listenerStale()).toBe(true);
    onError?.(new Error('blocked'));
    expect(svc.$listPaused()).toBe(true);
  });

  it('says the list is paused after 10 s of trailing', async () => {
    await openListening();
    onStamp?.(stampOf(0), { fromCache: false });
    expect(svc.$listPaused()).toBe(false);
    await clock.advance(UPDATING_NOTICE_MS);
    expect(svc.$listPaused()).toBe(true);
  });

  it('m7: close resets everything, so the next show inherits nothing', async () => {
    await openListening();
    lives[0].reject(new Error('late')); // ignored: already answered
    await clock.advance(LISTENER_FALLBACK_MS);
    expect(svc.$live()).toBeDefined();
    svc.close();
    expect(svc.$live()).toBeUndefined();
    expect(svc.$view()).toBeUndefined();
    expect(svc.$liveError()).toBe(false);
    expect(svc.$finalCountPending()).toBe(false);
    expect(svc.$listPaused()).toBe(false);
    expect(svc.$listenerStale()).toBe(false);
    expect(clock.pending()).toEqual([]);
  });

  it('marks counts errors and clears them on the next answer', async () => {
    svc.open('k7f2xm', clock);
    lives[0].reject(new Error('down'));
    await flush();
    expect(svc.$liveError()).toBe(true);
    await clock.advance(5000);
    lives[1].resolve(live(0, 0, { mode: 'poll' }));
    await flush();
    expect(svc.$liveError()).toBe(false);
    svc.ngOnDestroy();
  });

  it('reconnect ("Retry now") resends the outstanding list and asks the counts at once', async () => {
    svc.open('k7f2xm', clock);
    lives[0].reject(new Error('down'));
    await flush();
    const before = lives.length;
    svc.reconnect();
    expect(lives.length).toBe(before + 1);
    svc.close();
  });

  it('seen() takes another answer\'s public fields like a delivery of the note', async () => {
    await openListening();
    svc.seen({ ...stampOf(3, 2), current: 'q1' });
    expect(svc.$view()?.observed).toBe(3);
    expect(svc.$view()?.removed).toBe(2);
    expect(svc.$view()?.current).toBe('q1');
    svc.close();
  });
});
