// The host and moderator dashboard's screen logic, pure TypeScript (no
// Angular), so every rule here is unit-tested.
//
// Rules, from backstage docs/askstage/STORAGE_SHEETS.md (origin/main):
// - Roles (Appendix T): approve (T3), reject (T4) and hide (T4b) need a
//   moderator or above; present, finish, pause and close (T5) need a host or
//   organiser. The server checks again; the page only hides what would fail.
// - After End (T7) every one of these commands is refused, so the page offers
//   none of them once the public state is ending, ended or cancelled.
// - T4b hides an APPROVED question. Presenting and finished questions are not
//   hidable until the owner says yes to the T4b correction (sheet, "Also to
//   ask"), so the page does not offer it for them.
// - A finished question never reopens (D1).
// - "Paused" and "closed" stop submissions only; voting stays open until End.
// - At most 5,000 approved questions per show; the server refuses the 5,001st.

import type { ShowState, Submissions } from '../board/board-answers';
import type { BoardRow } from '../board/board-sync';
import type { StaffRole, WaitingQuestion } from './host-source';

/** Approved questions per show (Appendix A, Limits). */
export const APPROVED_QUESTIONS_PER_SHOW = 5_000;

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
  /** The question on air, if the list holds it. */
  readonly onAir?: BoardRow;
  /** Approved, not yet presented: by votes, ties by approval order. */
  readonly upNext: readonly BoardRow[];
  /** Finished: newest approval first. */
  readonly answered: readonly BoardRow[];
}

export function groupApproved(
  rows: readonly BoardRow[],
  current: string | undefined,
): ApprovedGroups {
  const onAir =
    rows.find((r) => r.id === current) ?? rows.find((r) => r.status === 'p');
  const upNext = rows
    .filter((r) => r !== onAir && !r.status)
    .sort((a, b) => (b.votes ?? 0) - (a.votes ?? 0) || a.n - b.n);
  const answered = rows
    .filter((r) => r !== onAir && r.status === 'f')
    .sort((a, b) => b.n - a.n);
  return { onAir, upNext, answered };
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

export interface ApprovedActions {
  /** Hide: moderator or above, approved (not presenting or finished). */
  readonly hide: boolean;
  /** Present: host, approved, and nothing else on air. */
  readonly present: boolean;
  /** Why present is not offered when the role allows it; shown as a hint. */
  readonly presentBlockedBy?: 'on-air';
}

export function approvedActions(
  ctx: DashboardContext,
  row: BoardRow,
): ApprovedActions {
  const perm = permissionsOf(ctx.role);
  const ok = usable(ctx) && !ctx.busy.has(row.id) && !row.status;
  const otherOnAir = !!ctx.onAir && ctx.onAir !== row.id;
  return {
    hide: perm.moderate && ok,
    present: perm.runShow && ok && !otherOnAir,
    ...(perm.runShow && otherOnAir
      ? { presentBlockedBy: 'on-air' as const }
      : {}),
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
  /** Reopen a pause. A close is final for the show (open question to the VM). */
  readonly resume: boolean;
  readonly close: boolean;
}

export function submissionsActions(ctx: DashboardContext): SubmissionsActions {
  const ok =
    permissionsOf(ctx.role).runShow &&
    usable(ctx) &&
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

/** A plain-language error for a refused or failed command. */
export function commandErrorText(err: unknown, fallback: string): string {
  const e = err as
    { status?: number; error?: { message?: string } } | undefined;
  const msg = e?.error?.message;
  if (typeof msg === 'string' && msg) return msg;
  if (e?.status === 403)
    return 'You are not a host or moderator of this show any more.';
  if (e?.status === 429)
    return 'Too many changes at once. Wait a second and try again.';
  return fallback;
}
