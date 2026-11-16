// The host and moderator dashboard's screen logic, pure TypeScript (no
// Angular), so every rule here is unit-tested.
//
// Rules, from backstage docs/askstage/STORAGE_SHEETS.md (origin/main):
// - Roles (Appendix T): approve (T3), reject (T4) and hide (T4b) need a
//   moderator or above; present, finish, pause and close (T5) need a host or
//   organiser. The server checks again; the page only hides what would fail.
// - Show states (owner, 2026-11-15): planning → scheduled → live → ended;
//   cancelled only from scheduled; no way back from any state. Planning is a
//   private preview with maybe no date yet (setting one does not publish):
//   Dates are set on the planning screens. Live: End only. A scheduled show not
//   started 24 h after its planned time is cancelled automatically.
// - After End (T7) every question command but Hide is refused: Hide stays on
//   an ended show's list. A cancelled show is read-only.
// - T4b hides an approved, a presenting (on air) or a finished (answered)
//   question; hiding the one on air takes it off air in the same step.
// - Present while another question is on air finishes the current one and
//   puts the new one on air in one step, so Present is never blocked by it.
// - A finished question never reopens (D1).
// - "Paused" and "closed" stop submissions only; voting stays open until End.
//   A pause reopens any number of times; a close is final.
// - The on-air / up-next / answered split is the audience page's
//   (audienceSections): on air comes ONLY from `current`.
// - At most 5,000 approved questions per show; the server refuses the 5,001st.

import { type AskstageErrorCode, errorCode, errorText } from '../api-errors';
import type { ShowState, Submissions } from '../board/board-answers';
import type { BoardRow, BoardView } from '../board/board-sync';
import { audienceSections } from '../audience/audience-sections';
import type { StaffRole, WaitingQuestion } from './host-source';

/** Approved questions per show (Appendix A, Limits). */
export const APPROVED_QUESTIONS_PER_SHOW = 5_000;

/** A scheduled show not started this long after its planned time is cancelled automatically. */
export const AUTO_CANCEL_AFTER_MS = 24 * 3600_000;

/** How often the dashboard re-reads the staff board while open. */
export const HOST_BOARD_POLL_MS = 5_000;

export interface StaffPermissions {
  /** T3, T4, T4b. */
  readonly moderate: boolean;
  /** T5: present, finish, pause, close. */
  readonly runShow: boolean;
}

export function permissionsOf(role: StaffRole | undefined): StaffPermissions {
  return {
    moderate: role === 'host' || role === 'moderator',
    runShow: role === 'host',
  };
}

/** True once End has run (T7) or the show was cancelled: every command is refused. */
export function isOver(state: ShowState | undefined): boolean {
  return state === 'ending' || state === 'ended' || state === 'cancelled';
}

/** The approved list split as the dashboard shows it. */
export interface ApprovedGroups {
  /** The question named by `current`, if the list holds it. */
  readonly onAir?: BoardRow;
  /** Every other question not finished or hidden: by votes, ties by approval order. */
  readonly upNext: readonly BoardRow[];
  /** Finished: newest approval first. */
  readonly answered: readonly BoardRow[];
}

export function groupApproved(
  view: Pick<BoardView, 'rows' | 'current'> | undefined,
): ApprovedGroups {
  const s = audienceSections(view as BoardView | undefined);
  return { onAir: s.onAir[0], upNext: s.upNext, answered: s.answered };
}

/** Waiting questions, oldest first (the order the server's index gives). */
export function orderQueue(
  queue: readonly WaitingQuestion[],
): WaitingQuestion[] {
  return [...queue].sort(
    (a, b) =>
      Date.parse(a.submittedAt) - Date.parse(b.submittedAt) ||
      a.id.localeCompare(b.id),
  );
}

export interface DashboardContext {
  readonly role: StaffRole | undefined;
  readonly state: ShowState | undefined;
  readonly submissions: Submissions | undefined;
  /** The question on air, if any. */
  readonly onAir: string | undefined;
  /** False while the staff board cannot be read: buttons wait for the reconnect. */
  readonly connected: boolean;
  /** A command is in flight for this ID (a question ID or 'submissions'). */
  readonly busy: ReadonlySet<string>;
}

export interface QueueActions {
  readonly approve: boolean;
  readonly reject: boolean;
}

export function queueActions(
  ctx: DashboardContext,
  q: WaitingQuestion,
): QueueActions {
  const ok =
    permissionsOf(ctx.role).moderate && usable(ctx) && !ctx.busy.has(q.id);
  return { approve: ok, reject: ok };
}

/** When a scheduled show with this planned start is cancelled automatically. */
export function autoCancelAt(start: string | undefined): number | undefined {
  const t = start === undefined ? NaN : Date.parse(start);
  return Number.isNaN(t) ? undefined : t + AUTO_CANCEL_AFTER_MS;
}

/**
 * The show's own commands (stubs in host-source.ts). Not Cancel: cancel_show
 * takes {spaceID, showID}, which the board does not answer; Cancel is on the
 * planning screens.
 */
export type ShowCommand = 'end';

export interface ShowActions {
  /** Live: → ending → ended (T7). */
  readonly end: boolean;
}

export function showActions(ctx: DashboardContext): ShowActions {
  const ok =
    permissionsOf(ctx.role).runShow && ctx.connected && !ctx.busy.has('show');
  return {
    end: ok && ctx.state === 'live',
  };
}

export interface ApprovedActions {
  /** Hide (T4b): moderator or above, on an approved, on-air or answered question. */
  readonly hide: boolean;
  /** Present: host, on a plain approved question, even while another is on air. */
  readonly present: boolean;
  /** Present also finishes the question on air now; the button says so. */
  readonly presentFinishesCurrent?: true;
}

export function approvedActions(
  ctx: DashboardContext,
  row: BoardRow,
): ApprovedActions {
  const perm = permissionsOf(ctx.role);
  const free = !ctx.busy.has(row.id);
  const ok = usable(ctx) && free;
  const hidable = !row.status || row.status === 'p' || row.status === 'f';
  // Hide stays on an ended show's list (owner, 2026-11-15); not on a cancelled one.
  const hideOK =
    free && ctx.connected && !!ctx.state && ctx.state !== 'cancelled';
  const present = perm.runShow && ok && !row.status;
  const otherOnAir = !!ctx.onAir && ctx.onAir !== row.id;
  return {
    hide: perm.moderate && hideOK && hidable,
    present,
    ...(present && otherOnAir ? { presentFinishesCurrent: true as const } : {}),
  };
}

/** Finish (T5): host, on the question on air. */
export function canFinish(
  ctx: DashboardContext,
  row: BoardRow | undefined,
): boolean {
  return (
    !!row &&
    permissionsOf(ctx.role).runShow &&
    usable(ctx) &&
    !ctx.busy.has(row.id) &&
    row.status !== 'f'
  );
}

export interface SubmissionsActions {
  readonly pause: boolean;
  /** Reopen a pause, any number of times. A close is final for the show. */
  readonly resume: boolean;
  readonly close: boolean;
}

export function submissionsActions(ctx: DashboardContext): SubmissionsActions {
  const ok =
    permissionsOf(ctx.role).runShow &&
    usable(ctx) &&
    ctx.state !== 'planning' &&
    !ctx.busy.has('submissions');
  return {
    pause: ok && ctx.submissions === 'open',
    resume: ok && ctx.submissions === 'paused',
    close: ok && (ctx.submissions === 'open' || ctx.submissions === 'paused'),
  };
}

function usable(ctx: DashboardContext): boolean {
  return ctx.connected && !!ctx.state && !isOver(ctx.state);
}

/** "2 min ago" for a waiting question. */
export function agoText(iso: string, now: number): string {
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  if (Number.isNaN(s)) return '';
  if (s < 60) return 'just now';
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min ago`;
  return `${Math.floor(m / 60)} h ago`;
}

/**
 * A plain-language error for a refused or failed command, by the refusal's
 * code (../api-errors.ts; owner 2026-11-15). Staff wording for the codes the
 * dashboard meets most; `fallback` when the outcome is unknown.
 */
export function commandErrorText(err: unknown, fallback: string): string {
  const code = errorCode(err);
  if (code && STAFF_TEXT[code]) return STAFF_TEXT[code];
  if (!code) {
    // An answer without an AskStage body (a proxy, or the network).
    const status = (err as { status?: number } | undefined)?.status;
    if (status === 403) return STAFF_TEXT.forbidden as string;
    if (status === 429) return STAFF_TEXT.too_fast as string;
  }
  return errorText(err, fallback);
}

const STAFF_TEXT: Partial<Record<AskstageErrorCode, string>> = {
  forbidden: 'You are not a host or moderator of this show any more.',
  too_fast: 'Too many changes at once. Wait a second and try again.',
  stale:
    'Someone else changed whether questions are open. The dashboard shows the current setting; check it and choose again.',
  invalid_state:
    'Not possible now: the question or the show has moved on. The dashboard shows the current state.',
};

/**
 * The creator's "after the show" summary (PHASED_PLAN journey step 12, X3):
 * questions, votes, call-ins and question-page participants.
 *
 * Only what the client can already read is counted here. The backend counts
 * all four once after End (`usage` on the show record) but no route returns
 * it yet, so call-ins and participants have no figure: they are listed in
 * `missing` and the page says so rather than showing a zero.
 */
export interface UsageSummary {
  /**
   * `loading`: the public list has not arrived yet; `failed`: it has not
   * arrived and the board reports trouble reading. Neither shows a figure.
   */
  readonly status: 'loading' | 'loaded' | 'failed';
  /** Approved questions still on the list; undefined unless `loaded`. */
  readonly questions: number | undefined;
  /** Votes on those questions; undefined until a vote count has been read. */
  readonly votes: number | undefined;
  /** Figures of the plan's summary that no route returns yet. */
  readonly missing: readonly UsageMissing[];
}

export type UsageMissing = 'call-ins' | 'question-page participants';

export function isFinished(state: ShowState | undefined): boolean {
  return state === 'ending' || state === 'ended';
}

/**
 * `view` is the audience board's view; `readFailed` is true when the board
 * reports it cannot read (counts error, or the list trailing for long). A
 * question count of 0 is only ever shown for a list that has really loaded.
 */
export function usageSummary(
  view: BoardView | undefined,
  readFailed = false,
): UsageSummary {
  const missing: readonly UsageMissing[] = [
    'call-ins',
    'question-page participants',
  ];
  if (!view || view.listVersion < 0) {
    return {
      status: readFailed ? 'failed' : 'loading',
      questions: undefined,
      votes: undefined,
      missing,
    };
  }
  let votes: number | undefined;
  for (const r of view.rows) {
    if (r.votes !== undefined) votes = (votes ?? 0) + r.votes;
  }
  // The backend keys counts only for questions with votes, so counts that
  // were read but name no row mean zero votes, not "not counted yet".
  if (votes === undefined && view.countsAsOf !== undefined) votes = 0;
  return { status: 'loaded', questions: view.rows.length, votes, missing };
}
