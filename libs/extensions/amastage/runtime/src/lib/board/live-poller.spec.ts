// @vitest-environment node
import { beforeEach, describe, expect, it } from 'vitest';
import type { LiveAnswer } from './board-answers';
import { FakeClock, flush, live } from './board-fakes.testing';
import { LivePoller } from './live-poller';

let clock: FakeClock;
let asks: { resolve(a: LiveAnswer): void; reject(e: unknown): void }[];
let answers: LiveAnswer[];
let errors: number;
let pending: number;
let poller: LivePoller;

beforeEach(() => {
  clock = new FakeClock();
  clock.t = Date.parse('2026-11-18T17:00:00Z');
  asks = [];
  answers = [];
  errors = 0;
  pending = 0;
  poller = new LivePoller({
    clock,
    source: {
      live: () =>
        new Promise((resolve, reject) => asks.push({ resolve, reject })),
    },
    onAnswer: (a) => answers.push(a),
    onError: () => errors++,
    onFinalCountPending: () => pending++,
  });
});

async function answer(a: LiveAnswer) {
  asks[asks.length - 1].resolve(a);
  await flush();
}

describe('LivePoller', () => {
  it('asks at once, then every pollSeconds', async () => {
    poller.start();
    expect(asks).toHaveLength(1);
    await answer(live(1, 0, { pollSeconds: 5 }));
    expect(answers).toHaveLength(1);
    await clock.advance(4999);
    expect(asks).toHaveLength(1);
    await clock.advance(1);
    expect(asks).toHaveLength(2);
  });

  it('stops asking at "ended" and when pollSeconds is 0', async () => {
    poller.start();
    await answer(live(9, 0, { state: 'ended', pollSeconds: 300 }));
    await clock.advance(600_000);
    expect(asks).toHaveLength(1);

    const p2 = new LivePoller({
      clock,
      source: {
        live: () =>
          new Promise((resolve) =>
            asks.push({ resolve, reject: () => undefined }),
          ),
      },
      onAnswer: () => undefined,
    });
    p2.start();
    await answer(live(9, 0, { state: 'cancelled', pollSeconds: 0 }));
    await clock.advance(600_000);
    expect(asks).toHaveLength(2);
  });

  it('retries 5 s after a failed ask', async () => {
    poller.start();
    asks[0].reject(new Error('down'));
    await flush();
    expect(errors).toBe(1);
    await clock.advance(5000);
    expect(asks).toHaveLength(2);
  });

  it('switches to the last-hour rate by itself from the scheduled start', async () => {
    poller.start();
    // Start at 18:02, so the last hour begins at 17:02: 2 minutes from now.
    await answer(
      live(1, 0, {
        state: 'scheduled',
        pollSeconds: 300,
        header: { code: 'k7f2xm', start: '2026-11-18T18:02:00Z' },
      }),
    );
    expect(clock.pending()).toEqual([120_000]);
  });

  it('keeps the 5-minute rate when the last hour is further than that', async () => {
    poller.start();
    await answer(
      live(1, 0, {
        state: 'scheduled',
        pollSeconds: 300,
        header: { code: 'k7f2xm', start: '2026-11-18T20:00:00Z' },
      }),
    );
    expect(clock.pending()).toEqual([300_000]);
  });

  it('gives up 5 minutes after End without an "ended" answer', async () => {
    poller.start();
    for (let i = 0; i <= 60; i++) {
      await answer(live(5, 0, { state: 'ending', pollSeconds: 5 }));
      if (pending) break;
      await clock.advance(5000);
    }
    expect(pending).toBe(1);
    const n = asks.length;
    await clock.advance(60_000);
    expect(asks).toHaveLength(n);
  });

  it('stop cancels the next ask and ignores a late answer', async () => {
    poller.start();
    await answer(live(1, 0));
    poller.stop();
    await clock.advance(60_000);
    expect(asks).toHaveLength(1);
    const p = new LivePoller({
      clock,
      source: {
        live: () =>
          new Promise((resolve, reject) => asks.push({ resolve, reject })),
      },
      onAnswer: (a) => answers.push(a),
      onError: () => errors++,
    });
    p.start();
    p.stop();
    asks[1].resolve(live(2, 0));
    asks[1].reject(new Error('x'));
    await flush();
    expect(answers).toHaveLength(1);
    const p3 = new LivePoller({
      clock,
      source: { live: () => Promise.reject(new Error('down')) },
      onAnswer: () => undefined,
      onError: () => errors++,
    });
    p3.start();
    p3.stop();
    await flush();
    expect(errors).toBe(0);
  });

  it('M1: an ask with no answer counts as failed after 15 s and the next ask follows', async () => {
    poller.start();
    await clock.advance(15_000);
    expect(errors).toBe(1);
    await clock.advance(5_000);
    expect(asks).toHaveLength(2);
    // The lost ask answers late: handed on (P0 decides), but no second schedule.
    asks[0].resolve(live(7, 0, { pollSeconds: 5 }));
    await flush();
    expect(answers.map((a) => a.v)).toEqual([7]);
    await answer(live(8, 0, { pollSeconds: 5 }));
    expect(clock.pending()).toEqual([5000]);
  });

  it('M1: ten minutes of lost asks keep asking', async () => {
    poller.start();
    await clock.advance(600_000);
    expect(asks.length).toBeGreaterThanOrEqual(30);
  });

  it('M1: the connection coming back asks at once, but not over an ask in flight', async () => {
    poller.start();
    await answer(live(1, 0, { pollSeconds: 300, state: 'scheduled' }));
    poller.connectionRestored();
    expect(asks).toHaveLength(2);
    poller.connectionRestored();
    expect(asks).toHaveLength(2);
    await answer(live(1, 0, { state: 'ended', pollSeconds: 0 }));
    poller.connectionRestored();
    expect(asks).toHaveLength(2);
  });

  it('m4: a stamp saying live asks at once instead of waiting out the scheduled rate', async () => {
    poller.start();
    await answer(live(1, 0, { state: 'scheduled', pollSeconds: 300 }));
    poller.noteState('scheduled');
    expect(asks).toHaveLength(1);
    poller.noteState('live');
    expect(asks).toHaveLength(2);
    poller.noteState(undefined);
    poller.noteState('live');
    expect(asks).toHaveLength(2);
  });

  it('m4: inside the last hour asks every 60 s even when a cached answer says 300', async () => {
    poller.start();
    await answer(
      live(1, 0, {
        state: 'scheduled',
        pollSeconds: 300,
        header: { code: 'k7f2xm', start: '2026-11-18T17:30:00Z' },
      }),
    );
    expect(clock.pending()).toEqual([60_000]);
    // A later answer without a start keeps the start already known.
    await clock.advance(60_000);
    await answer(live(1, 0, { state: 'scheduled', pollSeconds: 300 }));
    expect(clock.pending()).toEqual([60_000]);
  });

  it('m6: the 5-minute limit starts at the first "ending" from any source, and failed asks respect it', async () => {
    poller.start();
    await answer(live(5, 0, { state: 'live', pollSeconds: 5 }));
    poller.noteState('ending'); // from the stamp
    for (let i = 0; i < 100 && !pending; i++) {
      await clock.advance(5000);
      asks[asks.length - 1].reject(new Error('down'));
      await flush();
    }
    expect(pending).toBe(1);
    expect(clock.t - Date.parse('2026-11-18T17:00:00Z')).toBeLessThanOrEqual(
      5 * 60_000 + 10_000,
    );
    const n = asks.length;
    await clock.advance(60_000);
    poller.connectionRestored();
    expect(asks).toHaveLength(n);
  });

  it('m6: an "ending" answer near the limit waits only until the limit', async () => {
    poller.start();
    poller.noteState('ending');
    await clock.advance(5 * 60_000 - 2000);
    await answer(live(5, 0, { state: 'ending', pollSeconds: 5 }));
    expect(clock.pending()).toContain(2000);
  });
});
