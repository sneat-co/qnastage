// AskStage refusals, translated by their machine code (owner, 2026-11-15).
//
// Every refusal of the AskStage routes has the body
// `{"error":{"code","message"}}` (backend/api4askstage/errors.go; goldens
// error_*.json). The page never shows the server's message: it shows its own
// text for the code, and an unknown code, or no body at all (a lost answer),
// falls back to the caller's "outcome unknown" text.
//
// `too_fast` (429, Retry-After 1) and `try_again` (503, Retry-After 2) are
// repeated by the page itself, after the server's Retry-After.

/** Every code of the route table (VM 2026-11-15T07:58Z, plus `stale` for staff). */
export type AskstageErrorCode =
  | 'unauthenticated'
  | 'forbidden'
  | 'show_not_found'
  | 'question_not_found'
  | 'not_found'
  | 'bad_request'
  | 'body_too_large'
  | 'method_not_allowed'
  | 'too_fast'
  | 'try_again'
  | 'show_ended'
  | 'show_not_started'
  | 'submissions_closed'
  | 'too_many_waiting'
  | 'list_full'
  | 'not_votable'
  | 'count_not_due'
  | 'stale'
  | 'invalid_state'
  | 'limit_reached'
  | 'unavailable'
  | 'already_dated'
  | 'no_calendar_entry'
  | 'video_not_available'
  | 'start_passed';

const ERROR_TEXT: Record<AskstageErrorCode, string> = {
  unauthenticated: 'Sign in to do this.',
  forbidden: 'You are not on this show’s team for this.',
  show_not_found: 'We can’t find a show with this code.',
  question_not_found: 'This question is no longer in the show.',
  not_found: 'Something went wrong on our side. Reload the page.',
  bad_request: 'This was not accepted. Check what you typed and try again.',
  body_too_large: 'This is too long to send.',
  method_not_allowed: 'Something went wrong on our side. Reload the page.',
  too_fast: 'One action a second. Wait a moment and try again.',
  try_again: 'AskStage is busy. Try again in a few seconds.',
  show_ended: 'This show has ended.',
  show_not_started: 'This show has not started yet.',
  submissions_closed: 'Questions are not open right now.',
  too_many_waiting:
    'You already have 3 questions waiting for approval. Send another once one of them is approved or not picked.',
  list_full: 'The list is full for this show.',
  not_votable: 'This question is not open for votes.',
  count_not_due: 'The count waits a minute after the show ends.',
  stale: 'The show changed. Check it and try again.',
  invalid_state:
    'This is not possible right now. The show or the question has moved on.',
  limit_reached: 'You have reached the limit of shows.',
  unavailable: 'AskStage is not available right now. Try again later.',
  already_dated: 'This show already has a date.',
  no_calendar_entry:
    'This show has no date and time yet. It needs one before it can be published.',
  video_not_available: 'Paid video shows are not available yet.',
  start_passed:
    'This show’s start time has passed. Move it to a later time first.',
};

/**
 * create_show's limit_reached names its limit (`error.limit`, slice 5 goldens
 * error_limit_*.json). `notStarted` counts live shows too (Sheet 1d C-3).
 */
const LIMIT_TEXT: Record<string, string> = {
  notStarted:
    'You already have 20 planned, published or live shows. Delete a plan, cancel a published show, or end a live show first.',
  perDay: 'You created 50 shows today (UTC). Try again tomorrow.',
  moves: 'The start time can’t be changed again.',
};

/** The machine code of an AskStage refusal: `err.error.error.code`, if it is one we know. */
export function errorCode(err: unknown): AskstageErrorCode | undefined {
  const code = (err as { error?: { error?: { code?: unknown } } })?.error?.error
    ?.code;
  return typeof code === 'string' && code in ERROR_TEXT
    ? (code as AskstageErrorCode)
    : undefined;
}

/** The page's text for a refusal, or `fallback` when the outcome is unknown. */
export function errorText(err: unknown, fallback: string): string {
  const code = errorCode(err);
  if (code === 'limit_reached') {
    const limit = (err as { error?: { error?: { limit?: unknown } } })?.error
      ?.error?.limit;
    if (typeof limit === 'string' && LIMIT_TEXT[limit])
      return LIMIT_TEXT[limit];
  }
  return code ? ERROR_TEXT[code] : fallback;
}

/**
 * Answers the page repeats by itself: `too_fast` and `try_again`. A 429 or
 * 503 without an AskStage body (a proxy's answer) counts too; `unavailable`
 * does not (the server is down, not busy).
 */
export function isTryAgain(err: unknown): boolean {
  const code = errorCode(err);
  if (code) return code === 'too_fast' || code === 'try_again';
  const status = (err as { status?: number })?.status;
  return status === 429 || status === 503;
}

/** Longest wait the page accepts from a Retry-After header. */
const MAX_RETRY_AFTER_MS = 10_000;

/**
 * The wait before an automatic repeat: the server's Retry-After (seconds) when
 * it sent one, otherwise 1–3 s.
 */
export function tryAgainDelayMs(
  err: unknown,
  random: () => number = Math.random,
): number {
  const headers = (err as { headers?: { get?(name: string): string | null } })
    ?.headers;
  const raw =
    typeof headers?.get === 'function' ? headers.get('Retry-After') : null;
  const s = raw === null || raw === undefined ? NaN : Number(raw.trim());
  if (Number.isFinite(s) && s >= 0)
    return Math.min(Math.max(s * 1000, 1000), MAX_RETRY_AFTER_MS);
  return 1000 + Math.floor(random() * 2000);
}
