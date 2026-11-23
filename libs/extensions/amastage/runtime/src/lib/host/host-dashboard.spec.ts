import { describe, expect, it } from 'vitest';
import { type BoardRow, REMOVED_TEXT } from '../board/board-sync';
import {
  agoText,
  approvedActions,
  canFinish,
  commandErrorText,
  groupApproved,
  isOver,
  orderQueue,
  permissionsOf,
  queueActions,
  showActions,
  autoCancelAt,
  AUTO_CANCEL_AFTER_MS,
  submissionsActions,
  takesLive,
  type DashboardContext,
} from './host-dashboard';
import type { WaitingQuestion } from './host-source';

const ctx = (over: Partial<DashboardContext> = {}): DashboardContext => ({
  role: 'host',
  state: 'live',
  submissions: 'open',
  onAir: undefined,
  connected: true,
  busy: new Set(),
  ...over,
});

const row = (
  id: string,
  n: number,
  over: Partial<BoardRow> = {},
): BoardRow => ({
  id,
  n,
  text: `question ${id}`,
  ...over,
});

const waiting = (id: string, at: string): WaitingQuestion => ({
  id,
  text: id,
  name: 'V',
  submittedAt: at,
});

describe('permissionsOf (Appendix T roles)', () => {
  it('lets a host do everything', () => {
    expect(permissionsOf('host')).toEqual({ moderate: true, runShow: true });
  });
  it('lets a moderator approve, reject and hide only (T3, T4, T4b)', () => {
    expect(permissionsOf('moderator')).toEqual({
      moderate: true,
      runShow: false,
    });
  });
  it('gives nothing before the role is known', () => {
    expect(permissionsOf(undefined)).toEqual({
      moderate: false,
      runShow: false,
    });
  });
});

describe('isOver (T7)', () => {
  it.each([
    ['ending', true],
    ['ended', true],
    ['cancelled', true],
    ['live', false],
    ['scheduled', false],
    [undefined, false],
  ] as const)('%s → %s', (state, over) => {
    expect(isOver(state)).toBe(over);
  });
});

describe('groupApproved', () => {
  it('puts the current question on air, sorts the rest by votes then approval order, and lists answered newest first', () => {
    const rows = [
      row('a', 1, { status: 'p', votes: 9 }),
      row('b', 2, { votes: 5 }),
      row('c', 3, { votes: 7 }),
      row('d', 4, { votes: 5 }),
      row('e', 5, { status: 'f' }),
      row('f', 6, { status: 'f' }),
      row('g', 7),
    ];
    const g = groupApproved({ rows, current: 'a' });
    expect(g.onAir?.id).toBe('a');
    expect(g.upNext.map((r) => r.id)).toEqual(['c', 'b', 'd', 'g']);
    expect(g.answered.map((r) => r.id)).toEqual(['f', 'e']);
  });

  it('puts on air ONLY the question named by current, as the audience page does (audienceSections)', () => {
    const g = groupApproved({
      rows: [row('a', 1, { status: 'p' }), row('b', 2)],
      current: undefined,
    });
    expect(g.onAir).toBeUndefined();
    expect(g.upNext.map((r) => r.id)).toEqual(['a', 'b']);
  });

  it('never lists a hidden question', () => {
    const g = groupApproved({
      rows: [row('a', 1, { status: 'h' }), row('b', 2)],
      current: 'b',
    });
    expect(g.onAir?.id).toBe('b');
    expect(g.upNext).toHaveLength(0);
    expect(g.answered).toHaveLength(0);
  });

  it('has nothing on air when nothing is presenting', () => {
    const g = groupApproved({ rows: [row('a', 1)], current: undefined });
    expect(groupApproved(undefined).upNext).toEqual([]);
    expect(g.onAir).toBeUndefined();
    expect(g.upNext).toHaveLength(1);
  });
});

describe('orderQueue', () => {
  it('orders waiting questions oldest first, ties by ID, without changing the input', () => {
    const q = [
      waiting('b', '2026-11-20T18:02:00Z'),
      waiting('c', '2026-11-20T18:01:00Z'),
      waiting('a', '2026-11-20T18:02:00Z'),
    ];
    expect(orderQueue(q).map((x) => x.id)).toEqual(['c', 'a', 'b']);
    expect(q[0].id).toBe('b');
  });
});

describe('queueActions (T3, T4)', () => {
  const q = waiting('q1', '2026-11-20T18:00:00Z');
  it('offers approve and decline to hosts and moderators', () => {
    expect(queueActions(ctx(), q)).toEqual({ approve: true, reject: true });
    expect(queueActions(ctx({ role: 'moderator' }), q)).toEqual({
      approve: true,
      reject: true,
    });
  });
  it('offers them before going live too', () => {
    expect(queueActions(ctx({ state: 'scheduled' }), q).approve).toBe(true);
  });
  it.each([
    ['after End', { state: 'ending' as const }],
    ['while disconnected', { connected: false }],
    ['while a command for it is in flight', { busy: new Set(['q1']) }],
    ['before the role is known', { role: undefined }],
    ['before the state is known', { state: undefined }],
  ])('offers nothing %s', (_, over) => {
    expect(queueActions(ctx(over), q)).toEqual({
      approve: false,
      reject: false,
    });
  });
});

describe('approvedActions (T4b, T5 present)', () => {
  it('lets a host present and hide a plain approved question', () => {
    expect(approvedActions(ctx(), row('b', 2))).toEqual({
      hide: true,
      present: true,
    });
  });
  it('lets a moderator hide but never present', () => {
    expect(approvedActions(ctx({ role: 'moderator' }), row('b', 2))).toEqual({
      hide: true,
      present: false,
    });
    expect(
      approvedActions(ctx({ role: 'moderator', onAir: 'a' }), row('b', 2))
        .presentFinishesCurrent,
    ).toBeUndefined();
  });
  it('presents while another question is on air, and says the current one gets finished', () => {
    expect(approvedActions(ctx({ onAir: 'a' }), row('b', 2))).toEqual({
      hide: true,
      present: true,
      presentFinishesCurrent: true,
    });
  });
  it('hides presenting and finished questions too, for hosts and moderators (T4b)', () => {
    for (const role of ['host', 'moderator'] as const) {
      for (const status of ['p', 'f'] as const) {
        expect(
          approvedActions(ctx({ role, onAir: 'a' }), row('a', 1, { status })),
        ).toEqual({ hide: true, present: false });
      }
    }
  });
  it('never presents a presenting or finished question', () => {
    expect(approvedActions(ctx(), row('a', 1, { status: 'f' })).present).toBe(
      false,
    );
  });
  it('turns Present off for a video question when a demo has none left, and keeps it for text', () => {
    const used = ctx({ demoCaps: { videoQuestionsLeft: 0, guestsLeft: 1 } });
    expect(approvedActions(used, row('v', 3, { clip: 'clip' })).present).toBe(
      false,
    );
    expect(approvedActions(used, row('t', 4)).present).toBe(true);
    const left = ctx({ demoCaps: { videoQuestionsLeft: 1, guestsLeft: 0 } });
    expect(approvedActions(left, row('v', 3, { clip: 'clip' })).present).toBe(
      true,
    );
  });
  it('words the demo refusals the server can still send', () => {
    const refused = (code: string) => ({
      error: { error: { code } },
    });
    expect(
      commandErrorText(refused('demo_video_question_limit'), 'fallback'),
    ).toContain('2 video questions');
    expect(commandErrorText(refused('demo_guest_limit'), 'fallback')).toContain(
      '2 guests on air',
    );
  });
  it('offers nothing after a cancel, while disconnected or while busy', () => {
    for (const over of [
      { state: 'cancelled' as const },
      { connected: false },
      { busy: new Set(['b']) },
    ]) {
      expect(approvedActions(ctx(over), row('b', 2))).toMatchObject({
        hide: false,
        present: false,
      });
    }
  });
});

describe('takesLive', () => {
  it('takes a row live only on a live-take board', () => {
    expect(takesLive(true, row('a', 1))).toBe(true);
    expect(takesLive(false, row('a', 1))).toBe(false);
    expect(takesLive(undefined, row('a', 1))).toBe(false);
  });
  it('presents a question its author removed plainly: the backend refuses a take of removed text', () => {
    expect(takesLive(true, row('a', 1, { text: REMOVED_TEXT }))).toBe(false);
  });
  it('presents plainly while the text is withheld', () => {
    expect(takesLive(true, row('a', 1, { text: undefined }))).toBe(false);
  });
});

describe('canFinish (T5 finish)', () => {
  it('lets a host mark the question on air answered', () => {
    expect(canFinish(ctx({ onAir: 'a' }), row('a', 1, { status: 'p' }))).toBe(
      true,
    );
  });
  it('refuses moderators, finished questions, missing rows and ended shows', () => {
    expect(
      canFinish(ctx({ role: 'moderator' }), row('a', 1, { status: 'p' })),
    ).toBe(false);
    expect(canFinish(ctx(), row('a', 1, { status: 'f' }))).toBe(false);
    expect(canFinish(ctx(), undefined)).toBe(false);
    expect(
      canFinish(ctx({ state: 'ended' }), row('a', 1, { status: 'p' })),
    ).toBe(false);
    expect(
      canFinish(ctx({ busy: new Set(['a']) }), row('a', 1, { status: 'p' })),
    ).toBe(false);
  });
});

describe('submissionsActions (T5 pause, close)', () => {
  it('offers pause and close while open', () => {
    expect(submissionsActions(ctx())).toEqual({
      pause: true,
      resume: false,
      close: true,
    });
  });
  it('offers reopen and close while paused', () => {
    expect(submissionsActions(ctx({ submissions: 'paused' }))).toEqual({
      pause: false,
      resume: true,
      close: true,
    });
  });
  it('reopens a pause any number of times', () => {
    for (let i = 0; i < 3; i++) {
      expect(submissionsActions(ctx({ submissions: 'paused' })).resume).toBe(
        true,
      );
      expect(submissionsActions(ctx({ submissions: 'open' })).pause).toBe(true);
    }
  });
  it('offers nothing once closed: a close is final', () => {
    expect(submissionsActions(ctx({ submissions: 'closed' }))).toEqual({
      pause: false,
      resume: false,
      close: false,
    });
  });
  it('offers nothing to moderators, after End or while a change is in flight', () => {
    const none = { pause: false, resume: false, close: false };
    expect(submissionsActions(ctx({ role: 'moderator' }))).toEqual(none);
    expect(submissionsActions(ctx({ state: 'cancelled' }))).toEqual(none);
    expect(submissionsActions(ctx({ busy: new Set(['submissions']) }))).toEqual(
      none,
    );
  });
});

describe('showActions (planning → scheduled → live → ended; cancelled from scheduled)', () => {
  const none = {
    end: false,
  };
  it('planning: nothing (dates are set on the planning screens)', () => {
    expect(showActions(ctx({ state: 'planning' }))).toEqual(none);
  });
  it('scheduled: nothing (Cancel is on the planning screens: cancel_show takes IDs the board lacks)', () => {
    expect(showActions(ctx({ state: 'scheduled' }))).toEqual(none);
  });
  it('live: End only, no cancel once started', () => {
    expect(showActions(ctx({ state: 'live' }))).toEqual({
      ...none,
      end: true,
    });
  });
  it.each(['ending', 'ended', 'cancelled', undefined] as const)(
    '%s: nothing, there is no way back',
    (state) => {
      expect(showActions(ctx({ state }))).toEqual(none);
    },
  );
  it('offers nothing to moderators, while disconnected or while a show change is in flight', () => {
    for (const over of [
      { role: 'moderator' as const },
      { connected: false },
      { busy: new Set(['show']) },
    ]) {
      expect(showActions(ctx({ state: 'planning', ...over }))).toEqual(none);
      expect(showActions(ctx({ state: 'live', ...over }))).toEqual(none);
    }
  });
});

describe('autoCancelAt', () => {
  it('is 24 h after the planned start; none without a date', () => {
    expect(AUTO_CANCEL_AFTER_MS).toBe(24 * 3600_000);
    expect(autoCancelAt('2026-11-20T18:00:00Z')).toBe(
      Date.parse('2026-11-21T18:00:00Z'),
    );
    expect(autoCancelAt(undefined)).toBeUndefined();
    expect(autoCancelAt('nope')).toBeUndefined();
  });
});

describe('after End and in planning (owner 2026-11-15)', () => {
  it('keeps Hide on an ended show for hosts and moderators, and nothing else', () => {
    for (const role of ['host', 'moderator'] as const) {
      for (const status of [undefined, 'f'] as const) {
        expect(
          approvedActions(
            ctx({ role, state: 'ended' }),
            row('a', 1, { status }),
          ),
        ).toEqual({ hide: true, present: false });
      }
    }
    expect(
      canFinish(ctx({ state: 'ended' }), row('a', 1, { status: 'p' })),
    ).toBe(false);
  });
  it('offers no Hide on a cancelled show (read-only)', () => {
    expect(approvedActions(ctx({ state: 'cancelled' }), row('a', 1)).hide).toBe(
      false,
    );
  });
  it('offers no pause or close while planning', () => {
    expect(submissionsActions(ctx({ state: 'planning' }))).toEqual({
      pause: false,
      resume: false,
      close: false,
    });
  });
  it('isOver is false for planning', () => {
    expect(isOver('planning')).toBe(false);
  });
});

describe('agoText', () => {
  const now = Date.parse('2026-11-20T18:10:00Z');
  it.each([
    ['2026-11-20T18:09:30Z', 'just now'],
    ['2026-11-20T18:08:00Z', '2 min ago'],
    ['2026-11-20T16:00:00Z', '2 h ago'],
    ['2026-11-20T18:11:00Z', 'just now'],
    ['not a date', ''],
  ])('%s → %s', (iso, text) => {
    expect(agoText(iso, now)).toBe(text);
  });
});

describe('commandErrorText (N2: by code)', () => {
  const refusal = (status: number, code: string) => ({
    status,
    error: { error: { code, message: 'server wording, never shown' } },
  });
  it('translates by err.error.error.code, never the server message', () => {
    expect(commandErrorText(refusal(409, 'list_full'), 'x')).toBe(
      'The list is full for this show.',
    );
    expect(commandErrorText(refusal(409, 'stale'), 'x')).toMatch(
      /Someone else changed whether questions are open/,
    );
    expect(commandErrorText(refusal(409, 'invalid_state'), 'x')).toMatch(
      /moved on/,
    );
    expect(commandErrorText(refusal(403, 'forbidden'), 'x')).toMatch(
      /not a host or moderator/,
    );
    expect(commandErrorText({ error: { message: 'List full.' } }, 'x')).toBe(
      'x',
    );
  });
  it('explains a lost role and a rate limit without an AMAStage body', () => {
    expect(commandErrorText({ status: 403 }, 'x')).toMatch(
      /not a host or moderator/,
    );
    expect(commandErrorText({ status: 429 }, 'x')).toMatch(/try again/);
  });
  it('falls back otherwise', () => {
    expect(commandErrorText(new Error('boom'), 'fallback')).toBe('fallback');
    expect(commandErrorText(undefined, 'fallback')).toBe('fallback');
  });
});
