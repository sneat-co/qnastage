// @vitest-environment node
//
// Rule-by-rule tests of P0–P6 (STORAGE_SHEETS.md Appendix P), including the
// numbered races of its table that a single page can show.

import { beforeEach, describe, expect, it } from 'vitest';
import {
  FakeClock,
  FakeTransport,
  entry,
  flush,
  live,
  stamp,
} from './board-fakes.testing';
import { BoardSync } from './board-sync';

let clock: FakeClock;
let tr: FakeTransport;
let board: BoardSync;
let changes: number;

beforeEach(() => {
  clock = new FakeClock();
  tr = new FakeTransport();
  changes = 0;
  board = new BoardSync({ clock, transport: tr, onChange: () => changes++ });
});

/** Starts the page and shows list `v` holding `ns`, with closed pages `pca`. */
async function shown(
  v: number,
  ns: number[],
  pca: Record<string, number> = {},
  removedAt = 0,
) {
  board.start();
  await clock.advance(0);
  tr.lastList().resolve({
    v,
    removedAt,
    entries: ns.map(entry),
    pageChangedAt: pca,
  });
  await flush();
}

const texts = () => [...board.shownTexts().keys()].sort();

describe('first load', () => {
  it('asks list/0 at once and shows it', async () => {
    board.start();
    expect(board.view().textShown).toBe(false);
    await clock.advance(0);
    expect(tr.lists.map((l) => l.args[0])).toEqual([0]);
    tr.lastList().resolve({
      v: 3,
      removedAt: 1,
      entries: [entry(1), entry(2)],
      current: 'q2',
    });
    await flush();
    const vw = board.view();
    expect(vw).toMatchObject({
      textShown: true,
      updating: false,
      listVersion: 3,
      observed: 3,
      removed: 1,
      current: 'q2',
    });
    expect(vw.rows.map((r) => r.text)).toEqual(['text 1', 'text 2']);
    expect(changes).toBeGreaterThan(0);
  });
});

describe('P0 and P2: raise first, then ask with 3 s spacing', () => {
  it('asks a newly seen version at the 3 s mark after the previous ask', async () => {
    await shown(0, []);
    clock.t = 1000;
    board.onStamp(stamp(1, 0));
    await clock.advance(1000);
    expect(tr.lists).toHaveLength(1);
    await clock.advance(1000);
    expect(tr.lists.map((l) => l.args[0])).toEqual([0, 1]);
  });

  it('asks at once when the previous ask was at least 3 s ago, for the highest version seen', async () => {
    await shown(0, []);
    clock.t = 5000;
    board.onStamp(stamp(2, 0));
    board.onLive(live(4, 0));
    await clock.advance(0);
    expect(tr.lists.map((l) => l.args[0])).toEqual([0, 4]);
    expect(board.view()).toMatchObject({ observed: 4, updating: true });
  });

  it('does not ask while the shown list is current', async () => {
    await shown(5, [1]);
    board.onStamp(stamp(5, 0));
    await clock.advance(10_000);
    expect(tr.lists).toHaveLength(1);
  });
});

describe('P1: stop trusting stale text at once', () => {
  it('hides all text when removedAt passes the shown list, keeping numbers', async () => {
    await shown(40, [1, 2]);
    board.onStamp(stamp(42, 42));
    const vw = board.view();
    expect(vw.textShown).toBe(false);
    expect(vw.rows.map((r) => [r.n, r.text])).toEqual([
      [1, undefined],
      [2, undefined],
    ]);
  });

  it('keeps the old list visible on an approval or status change', async () => {
    await shown(40, [1]);
    board.onStamp(stamp(41, 0));
    expect(board.view()).toMatchObject({ textShown: true, updating: true });
    expect(texts()).toEqual(['q1']);
  });
});

describe('P3: take a list', () => {
  it('race 1: drops a delayed answer older than a seen removal and asks again', async () => {
    await shown(40, [1]);
    clock.t = 10_000;
    board.onStamp(stamp(42, 42));
    await clock.advance(0);
    const ask42 = tr.lastList();
    expect(ask42.args).toEqual([42]);
    ask42.resolve({ v: 41, removedAt: 0, entries: [entry(1), entry(2)] });
    await flush();
    expect(board.view()).toMatchObject({ listVersion: 40, textShown: false });
    expect(texts()).toEqual([]);
    await clock.advance(1000); // P5: retried after 1 s
    expect(tr.lastList().args).toEqual([42]);
    tr.lastList().resolve({ v: 42, removedAt: 42, entries: [entry(2)] });
    await flush();
    expect(texts()).toEqual(['q2']);
  });

  it('race 10: shows an answer below observed that holds no known removal', async () => {
    await shown(39, [1, 2]);
    clock.t = 10_000;
    board.onStamp(stamp(40, 40));
    await clock.advance(0);
    board.onStamp(stamp(41, 40));
    tr.lastList().resolve({ v: 40, removedAt: 40, entries: [entry(2)] });
    await flush();
    expect(board.view()).toMatchObject({
      listVersion: 40,
      observed: 41,
      textShown: true,
      updating: true,
    });
    expect(texts()).toEqual(['q2']);
  });

  it('retries a "not yet" answer with its labels raised first', async () => {
    await shown(0, []);
    clock.t = 5000;
    board.onStamp(stamp(3, 0));
    await clock.advance(0);
    tr.lastList().resolve({ v: 2, removedAt: 2, notYet: true });
    await flush();
    expect(board.view()).toMatchObject({
      removed: 2,
      listVersion: 0,
      textShown: false,
    });
    await clock.advance(1000);
    expect(tr.lastList().args).toEqual([3]);
  });

  it('backs off 1, 2, 4 … up to 30 s and resets after a shown list', async () => {
    await shown(0, []);
    clock.t = 5000;
    board.onStamp(stamp(1, 0));
    await clock.advance(0);
    const gaps: number[] = [];
    for (let i = 0; i < 7; i++) {
      tr.lastList().reject(new Error('down'));
      await flush();
      gaps.push(clock.pending()[0]);
      await clock.advance(clock.pending()[0]);
    }
    expect(gaps).toEqual([1000, 2000, 4000, 8000, 16000, 30000, 30000]);
    tr.lastList().resolve({ v: 1, removedAt: 0 });
    await flush();
    board.onStamp(stamp(2, 0));
    await clock.advance(3000);
    tr.lastList().reject(new Error('down'));
    await flush();
    expect(clock.pending()[0]).toBe(1000);
  });

  it('keeps the backoff for a dropped or "not yet" answer that arrives 3 s or more after its request', async () => {
    // Review (P5): P2's "ask at once" must not pre-empt the retry delay.
    await shown(0, []);
    clock.t = 5000;
    board.onStamp(stamp(3, 0));
    await clock.advance(0);
    await clock.advance(4000);
    tr.lastList().resolve({ v: 2, removedAt: 0, notYet: true });
    await flush();
    expect(clock.pending()[0]).toBe(1000);
    await clock.advance(1000);
    tr.lastList().resolve({ v: 0, removedAt: 0 });
    await flush();
    expect(clock.pending()[0]).toBe(2000);
  });

  it('counts a request with no answer after 15 s as failed, and still takes the late answer', async () => {
    await shown(0, []);
    clock.t = 5000;
    board.onStamp(stamp(1, 0));
    await clock.advance(0);
    const slow = tr.lastList();
    await clock.advance(15_000);
    await clock.advance(1000);
    expect(tr.lists).toHaveLength(3);
    slow.resolve({ v: 1, removedAt: 0, entries: [entry(1)] });
    await flush();
    expect(board.view().listVersion).toBe(1);
    expect(texts()).toEqual(['q1']);
  });
});

describe('P3 and P4: closed pages', () => {
  it("asks each closed page at the list's pageChangedAt and shows a fresh enough answer", async () => {
    await shown(5, [4], { '0': 3 });
    expect(tr.lastPage(0).args).toEqual([0, 3]);
    expect(board.view().pagesPending).toEqual([0]);
    tr.lastPage(0).resolve({
      v: 5,
      removedAt: 0,
      changedAt: 3,
      entries: [entry(1), entry(2), entry(3)],
    });
    await flush();
    expect(texts()).toEqual(['q1', 'q2', 'q3', 'q4']);
    expect(board.view().rows.map((r) => r.page)).toEqual([0, 0, 0, undefined]);
    expect(board.view().pagesPending).toEqual([]);
  });

  it('blanks a page at once when a newer list says it changed, and asks again', async () => {
    await shown(5, [4], { '0': 3 });
    tr.lastPage(0).resolve({
      v: 5,
      removedAt: 0,
      entries: [entry(1), entry(2), entry(3)],
    });
    await flush();
    clock.t = 10_000;
    board.onStamp(stamp(7, 0));
    await clock.advance(0);
    tr.lastList().resolve({
      v: 7,
      removedAt: 0,
      entries: [entry(4)],
      pageChangedAt: { '0': 7 },
    });
    await flush();
    expect(texts()).toEqual(['q4']);
    expect(tr.lastPage(0).args).toEqual([0, 7]);
  });

  it('race 3: holds a cached copy while text is hidden, then drops it for the newer page', async () => {
    await shown(12, [5], { '0': 10 });
    clock.t = 10_000;
    board.onStamp(stamp(13, 13));
    // The cached page-0 copy labelled 11 arrives: L 12 < removed 13 → held.
    tr.lastPage(0).resolve({
      v: 11,
      removedAt: 9,
      entries: [entry(1), entry(2)],
    });
    await flush();
    expect(texts()).toEqual([]);
    await clock.advance(0);
    tr.lastList().resolve({
      v: 13,
      removedAt: 13,
      entries: [entry(5)],
      pageChangedAt: { '0': 13 },
    });
    await flush();
    expect(texts()).toEqual(['q5']);
    expect(tr.lastPage(0).args).toEqual([0, 13]);
    tr.lastPage(0).resolve({ v: 13, removedAt: 13, entries: [entry(2)] });
    await flush();
    expect(texts()).toEqual(['q2', 'q5']);
  });

  it('shows a held page once a list makes it acceptable', async () => {
    await shown(12, [5], { '0': 10 });
    board.onStamp(stamp(13, 13));
    tr.lastPage(0).resolve({ v: 13, removedAt: 13, entries: [entry(1)] });
    await flush();
    expect(texts()).toEqual([]);
    clock.t = 10_000;
    await clock.advance(0);
    tr.lastList().resolve({
      v: 13,
      removedAt: 13,
      entries: [entry(5)],
      pageChangedAt: { '0': 10 },
    });
    await flush();
    expect(texts()).toEqual(['q1', 'q5']);
  });

  it("race 14: a page answer's removedAt hides text before the list catches up", async () => {
    await shown(12, [7], { '0': 10, '1': 11 }, 9);
    tr.lastPage(1).resolve({ v: 13, removedAt: 13, entries: [entry(4)] });
    await flush();
    expect(board.view()).toMatchObject({ removed: 13, textShown: false });
    tr.lastPage(0).resolve({ v: 11, removedAt: 9, entries: [entry(1)] });
    await flush();
    expect(texts()).toEqual([]);
  });

  it('race 15: shows a page copy that arrives before any answer carrying the removal', async () => {
    await shown(12, [7], { '0': 10 }, 9);
    tr.lastPage(0).resolve({ v: 11, removedAt: 9, entries: [entry(1)] });
    await flush();
    expect(texts()).toEqual(['q1', 'q7']);
    board.onStamp(stamp(13, 13));
    expect(texts()).toEqual([]);
  });

  it('keeps the newer of two acceptable page answers', async () => {
    await shown(12, [], { '0': 10 });
    const first = tr.lastPage(0);
    clock.t = 20_000;
    board.connectionRestored(); // pending page 0 is sent again
    const second = tr.lastPage(0);
    second.resolve({ v: 12, removedAt: 0, entries: [entry(2)] });
    await flush();
    first.resolve({ v: 10, removedAt: 0, entries: [entry(1)] });
    await flush();
    expect(texts()).toEqual(['q2']);
  });

  it('retries a "not found", "not yet" or failed page on its own, and never a page the list does not name', async () => {
    await shown(5, [], { '0': 3 });
    tr.lastPage(0).resolve({ v: 5, removedAt: 0, notFound: true });
    await flush();
    await clock.advance(1000);
    tr.lastPage(0).resolve({ v: 5, removedAt: 0, notYet: true });
    await flush();
    await clock.advance(2000);
    tr.lastPage(0).reject(new Error('down'));
    await flush();
    await clock.advance(4000);
    expect(tr.pages.map((p) => p.args)).toEqual([
      [0, 3],
      [0, 3],
      [0, 3],
      [0, 3],
    ]);
  });
});

describe('P5: resend on reconnect', () => {
  it('race 12: a page request that failed offline is resent at once when the connection is back', async () => {
    await shown(5, [], { '0': 3 });
    tr.lastPage(0).reject(new Error('offline'));
    await flush();
    clock.t = 500;
    board.connectionRestored();
    expect(tr.pages).toHaveLength(2);
  });

  it('resends the list at once, bypassing the spacing and the backoff', async () => {
    await shown(0, []);
    board.onStamp(stamp(3, 0));
    await clock.advance(3000);
    tr.lastList().reject(new Error('offline'));
    await flush();
    board.connectionRestored();
    expect(tr.lastList().args).toEqual([3]);
    expect(tr.lists).toHaveLength(3);
  });

  it('does nothing on reconnect when nothing is outstanding', async () => {
    await shown(3, []);
    board.connectionRestored();
    expect(tr.lists).toHaveLength(1);
  });
});

describe('P6: public fields and counts', () => {
  it('race 13: a delayed answer cannot undo a close or a pause', async () => {
    await shown(5, []);
    board.onStamp(stamp(6, 0, { submissions: 'closed', state: 'live' }));
    board.onLive(live(5, 0, { submissions: 'open' }));
    expect(board.view().submissions).toBe('closed');
    board.onLive(live(7, 0, { state: 'ending', submissions: 'closed' }));
    expect(board.view().state).toBe('ending');
  });

  it('takes the question on air from the highest version among stamp, live and list', async () => {
    await shown(5, [1, 2]);
    board.onStamp(stamp(6, 0, { current: 'q2' }));
    board.onLive(live(5, 0, { current: 'q1' }));
    expect(board.view().current).toBe('q2');
    board.onStamp(stamp(7, 0, { current: null }));
    expect(board.view().current).toBeUndefined();
  });

  it('shows counts only for questions on screen, and ignores older counts', async () => {
    await shown(5, [1]);
    board.onLive(
      live(5, 0, { counts: { q1: 4, q9: 50 }, asOf: '2026-11-18T19:00:10Z' }),
    );
    expect(board.view().rows).toEqual([
      expect.objectContaining({ id: 'q1', votes: 4 }),
    ]);
    board.onLive(
      live(5, 0, { counts: { q1: 1 }, asOf: '2026-11-18T19:00:05Z' }),
    );
    expect(board.view().rows[0].votes).toBe(4);
    board.onLive(live(5, 0, { counts: { q1: 6 }, asOf: 'not a time' }));
    expect(board.view().rows[0].votes).toBe(6);
    // The counts' age is on the view, from the newest asOf taken.
    expect(board.view().countsAsOf).toBe(Date.parse('2026-11-18T19:00:10Z'));
  });

  it('clears stale credit scores after release, hide and unavailable finance', async () => {
    await shown(5, [1, 2]);
    const boosted = { available: true, scores: { q1: 4, q2: 5 } };
    board.onLive(
      live(5, 0, {
        counts: { q1: 4 },
        boostRanking: boosted,
        asOf: '2026-11-18T19:00:05Z',
      }),
    );
    expect(board.view().rows.map((r) => r.rankScore)).toEqual([4, 5]);
    board.onLive(
      live(5, 0, {
        counts: { q1: 4 },
        boostRanking: { available: true, scores: { q1: 4, q2: 0 } },
        asOf: '2026-11-18T19:00:09Z',
      }),
    );
    board.onLive(
      live(5, 0, { boostRanking: boosted, asOf: '2026-11-18T19:00:04Z' }),
    );
    expect(board.view().rows[1].rankScore).toBe(0);
    board.onStamp(stamp(6, 6));
    expect(board.view().rows[1].rankScore).toBeUndefined();
    board.onLive(
      live(6, 6, {
        boostRanking: { available: false },
        asOf: '2026-11-18T19:00:10Z',
      }),
    );
    expect(board.view().boostRank).toBe('unavailable');
  });
  it('never ranks rows of one version with scores of another', async () => {
    await shown(5, [1, 2]);
    const at = (s: number) => `2026-11-18T19:00:${String(s).padStart(2, '0')}Z`;
    const scores = () => board.view().rows.map((r) => r.rankScore);
    board.onLive(
      live(5, 0, {
        boostRanking: { available: true, scores: { q1: 1, q2: 2 } },
        asOf: at(1),
      }),
    );
    expect(scores()).toEqual([1, 2]);
    // Newer scores arrive before their list: the rows keep the scores of
    // their own version (the previous consistent ranking).
    board.onLive(
      live(6, 0, {
        boostRanking: { available: true, scores: { q1: 9, q2: 8, q3: 7 } },
        asOf: at(2),
      }),
    );
    expect(board.view().listVersion).toBe(5);
    expect(scores()).toEqual([1, 2]);
    expect(board.view().boostRank).toBe('available');
    await clock.advance(3_000);
    tr.lastList().resolve({
      v: 6,
      removedAt: 0,
      entries: [1, 2, 3].map(entry),
    });
    await flush();
    expect(scores()).toEqual([9, 8, 7]);
    // Newer versions without their list keep the version-6 ranking.
    board.onStamp(stamp(8, 0));
    board.onLive(
      live(8, 0, {
        boostRanking: { available: true, scores: { q1: 1, q2: 1, q3: 1 } },
        asOf: at(3),
      }),
    );
    board.onLive(
      live(9, 0, {
        boostRanking: { available: true, scores: { q1: 2, q2: 2, q3: 2 } },
        asOf: at(4),
      }),
    );
    expect(scores()).toEqual([9, 8, 7]);
    // A list no ranking shares: plain order, nothing ranked.
    await clock.advance(3_000);
    tr.lastList().resolve({
      v: 10,
      removedAt: 0,
      entries: [1, 2, 3].map(entry),
    });
    await flush();
    expect(board.view().listVersion).toBe(10);
    expect(scores()).toEqual([undefined, undefined, undefined]);
    expect(board.view().boostRank).toBe('unavailable');
  });

  it('stops ranking when the latest answer carries no ranking, and keeps the matching one across bumps', async () => {
    await shown(5, [1, 2]);
    const at = (s: number) => `2026-11-18T19:01:${String(s).padStart(2, '0')}Z`;
    const scores = () => board.view().rows.map((r) => r.rankScore);
    board.onLive(
      live(5, 0, {
        boostRanking: { available: true, scores: { q1: 1, q2: 2 } },
        asOf: at(1),
      }),
    );
    // Two newer versions arrive before their list: the version-5 ranking stays.
    for (const v of [6, 7])
      board.onLive(
        live(v, 0, {
          boostRanking: { available: true, scores: { q1: v, q2: v } },
          asOf: at(v),
        }),
      );
    expect(scores()).toEqual([1, 2]);
    expect(board.view().boostRank).toBe('available');
    // End: the newest answer has no ranking. Nothing is ranked or labelled.
    board.onLive(live(8, 0, { state: 'ending', asOf: at(9) }));
    expect(scores()).toEqual([undefined, undefined]);
    expect(board.view().boostRank).toBeUndefined();
  });

  it('ranks only when the scores cover every ranked row', async () => {
    board.start();
    await clock.advance(0);
    tr.lastList().resolve({
      v: 5,
      removedAt: 0,
      entries: [
        entry(1),
        entry(2),
        entry(3),
        entry(4),
        { id: 'q5', n: 5, text: "removed at the author's request" },
      ],
      statusOf: { q3: 'f', q4: 'p' },
      current: 'q4',
    });
    await flush();
    const asOf = '2026-11-18T19:00:05Z';
    // On air (q4) and finished (q3) need no score; the backend scores a
    // removed question by its votes in the same snapshot.
    board.onLive(
      live(5, 0, {
        counts: { q5: 3 },
        current: 'q4',
        boostRanking: { available: true, scores: { q1: 1.5, q2: 2, q5: 3 } },
        asOf,
      }),
    );
    expect(board.view().rows.map((r) => r.rankScore)).toEqual([
      1.5,
      2,
      undefined,
      undefined,
      3,
    ]);
    board.onLive(
      live(5, 0, {
        current: 'q4',
        boostRanking: { available: true, scores: { q1: 1.5, q2: 2 } },
        asOf: '2026-11-18T19:00:06Z',
      }),
    );
    expect(board.view().rows.every((r) => r.rankScore === undefined)).toBe(
      true,
    );
    expect(board.view().boostRank).toBe('unavailable');
  });

  it('has no counts age before any counts answer', () => {
    expect(board.view().countsAsOf).toBeUndefined();
  });

  it('carries statuses from the list', async () => {
    board.start();
    await clock.advance(0);
    tr.lastList().resolve({
      v: 2,
      removedAt: 0,
      entries: [entry(1), { id: 'qh', n: 2, hidden: true }],
      statusOf: { q1: 'p' },
    });
    await flush();
    expect(board.view().rows).toEqual([
      expect.objectContaining({ id: 'q1', status: 'p' }),
    ]);
  });
});

describe('hidden questions', () => {
  it('keeps hidden entries out of the rows but lists their id, n and status apart', async () => {
    board.start();
    await clock.advance(0);
    tr.lastList().resolve({
      v: 2,
      removedAt: 0,
      entries: [entry(1), { id: 'qh', n: 2, hidden: true }],
    });
    await flush();
    const v = board.view();
    expect(v.rows.map((r) => r.id)).toEqual(['q1']);
    expect(v.hiddenRows).toEqual([{ id: 'qh', n: 2, status: 'h' }]);
  });
  it('has no hiddenRows without a hidden entry', async () => {
    await shown(1, [1]);
    expect('hiddenRows' in board.view()).toBe(false);
  });
});

describe('stop', () => {
  it('cancels timers and ignores later answers and deliveries', async () => {
    await shown(5, [], { '0': 3 });
    tr.lastPage(0).reject(new Error('down'));
    board.onStamp(stamp(6, 0));
    await flush();
    board.stop();
    expect(clock.pending()).toEqual([]);
    tr.lastList().resolve({ v: 9, removedAt: 0, entries: [entry(9)] });
    board.onStamp(stamp(10, 10));
    board.onLive(live(10, 10));
    board.connectionRestored();
    await clock.advance(60_000);
    expect(board.view().listVersion).toBe(5);
    expect(board.view().removed).toBe(0);
  });
});

describe('a cancelled show (slice 8: the Cancelled page lists no questions)', () => {
  /** Shows list 5 with q4 and closed page 0 holding q1..q3, counts for q1. */
  async function withClosedPage() {
    await shown(5, [4], { '0': 3 });
    tr.lastPage(0).resolve({
      v: 5,
      removedAt: 0,
      changedAt: 3,
      entries: [entry(1), entry(2), entry(3)],
    });
    board.onLive(live(5, 0, { counts: { q1: 7 } }));
    await flush();
    expect(texts()).toEqual(['q1', 'q2', 'q3', 'q4']);
  }

  it("drops shown closed pages the list no longer names (a labels-only answer), and a later removal's too", async () => {
    await withClosedPage();
    clock.t = 10_000;
    board.onStamp(stamp(6, 6, { submissions: 'closed' })); // the cancel's bump, a removal
    await clock.advance(0);
    tr.lastList().resolve({ v: 6, removedAt: 6 }); // labels only: no entries, no pages
    await flush();
    expect(board.view()).toMatchObject({
      textShown: true,
      listVersion: 6,
      pagesPending: [],
    });
    expect(board.view().rows).toEqual([]);
    // A hide after the cancel: a removal again, and still nothing.
    clock.t = 20_000;
    board.onStamp(stamp(7, 7, { submissions: 'closed' }));
    await clock.advance(0);
    tr.lastList().resolve({ v: 7, removedAt: 7 });
    await flush();
    expect(board.view().rows).toEqual([]);
    expect(tr.pages.filter((p) => p.args[0] === 0)).toHaveLength(1); // page 0 never asked again
  });

  it('forgets a dropped page: a later list naming it again asks for it afresh', async () => {
    await withClosedPage();
    clock.t = 10_000;
    board.onStamp(stamp(6, 6));
    await clock.advance(0);
    tr.lastList().resolve({ v: 6, removedAt: 6 });
    await flush();
    clock.t = 20_000;
    board.onStamp(stamp(7, 0));
    await clock.advance(0);
    tr.lastList().resolve({
      v: 7,
      removedAt: 6,
      entries: [entry(4)],
      pageChangedAt: { '0': 3 },
    });
    await flush();
    expect(tr.pages.filter((p) => p.args[0] === 0)).toHaveLength(2);
    expect(board.view().pagesPending).toEqual([0]);
    expect(texts()).toEqual(['q4']);
  });

  it("clears a dropped page's retry timer", async () => {
    await shown(5, [4], { '0': 3 });
    clock.t = 2500;
    tr.lastPage(0).reject(new Error('offline'));
    await flush();
    expect(clock.pending()).toEqual([1000]); // page 0's retry, at 3.5 s
    board.onStamp(stamp(6, 6)); // asked at the 3 s mark
    await clock.advance(500);
    tr.lastList().resolve({ v: 6, removedAt: 6 });
    await flush();
    expect(clock.pending()).toEqual([]);
  });

  it('lists no page as pending once the state is cancelled', async () => {
    await shown(5, [4], { '0': 3 }); // page 0 asked, not answered yet
    expect(board.view().pagesPending).toEqual([0]);
    board.onLive(live(6, 0, { state: 'cancelled', submissions: 'closed' }));
    expect(board.view().pagesPending).toEqual([]);
  });

  it('renders no questions, counts or current once the state is cancelled, whatever list it holds', async () => {
    await withClosedPage();
    board.onLive(
      live(6, 0, {
        state: 'cancelled',
        submissions: 'closed',
        current: 'q4',
        counts: { q1: 7 },
      }),
    );
    const vw = board.view();
    expect(vw).toMatchObject({
      state: 'cancelled',
      rows: [],
      pagesPending: [],
    });
    expect(vw.current).toBeUndefined();
    expect(texts()).toEqual([]);
  });
});

it('withdraws an approved clip and its duration at the first removal notice', async () => {
  board.start();
  await clock.advance(0);
  const publicEntry = {
    ...entry(1),
    clip: 'A'.repeat(32),
    sec: 21,
    ai: 'Alternate text',
    src: 'viewer' as const,
  };
  tr.lastList().resolve({ v: 2, removedAt: 0, entries: [publicEntry] });
  await flush();
  expect(board.view().rows[0]).toMatchObject({
    clip: publicEntry.clip,
    sec: 21,
  });
  board.onStamp(stamp(3, 3));
  expect(board.view().rows[0].clip).toBeUndefined();
  expect(board.view().rows[0].sec).toBeUndefined();
  expect(board.view().rows[0].ai).toBeUndefined();
  expect(board.view().rows[0].src).toBeUndefined();
});
