// AskStage refusals, translated by their machine code (owner, 2026-11-15).
//
// Every refusal of the AskStage routes has the body
// `{"error":{"code","message"}}` (backend/api4qnastage/errors.go; goldens
// error_*.json). The page never shows the server's message: it shows its own
// text for the code, and an unknown code, or no body at all (a lost answer),
// falls back to the caller's "outcome unknown" text.
//
// `too_fast` (429, Retry-After 1) and `try_again` (503, Retry-After 2) are
// repeated by the page itself, after the server's Retry-After.

/** Every code of the route table (VM 2026-11-15T07:58Z, plus `stale` for staff). */
export type QnastageErrorCode =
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
  | 'start_passed'
  | 'viewer_limit'
  | 'demo_cohost_limit'
  | 'demo_video_question_limit'
  | 'demo_guest_limit'
  | 'demo_pool_full'
  | 'demo_account_used'
  | 'room_not_open'
  | 'channel_not_linked'
  | 'channel_not_found'
  | 'channel_forbidden'
  | 'stream_key_unreadable'
  | 'vertical_destination_missing'
  | 'caption_not_found'
  | 'guest_invite_invalid'
  | 'guest_invite_closed'
  | 'guest_invites_unavailable'
  | 'guest_invite_not_yet'
  | 'guest_not_found'
  | 'stage_full'
  | 'full_sign_in_required'
  | 'ask_page_not_found'
  | 'ask_handle_unavailable'
  | 'show_slug_unavailable';

const ERROR_TEXT: Record<QnastageErrorCode, string> = {
  unauthenticated: 'Sign in to do this.',
  forbidden: 'You are not on this show’s team for this.',
  show_not_found: 'We can’t find a show with this code.',
  guest_invite_invalid:
    'This invite link is not valid. Check you copied all of it.',
  guest_invite_closed:
    'This invite is no longer valid. Ask the host for a new link.',
  guest_invites_unavailable: 'Guest invites are not available right now.',
  guest_not_found: 'This person is no longer a guest of the show.',
  stage_full:
    'The stage is full: at most 6 people can be on air (host, callers and guests together). Take someone off first.',
  guest_invite_not_yet:
    'This show is not published yet. Open the link again once it is.',
  full_sign_in_required: 'Sign in with a full account to do this.',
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
  viewer_limit: 'A show can have up to 20 viewers.',
  demo_cohost_limit: 'A demo can have one co-host or moderator, not more.',
  demo_video_question_limit:
    'A demo can play 2 video questions. Both have been played.',
  demo_guest_limit: 'A demo can have 2 guests on air. Both have been on air.',
  demo_pool_full:
    'All the free demos are taken for now. Try again later, or plan a new demo at €5.',
  room_not_open: 'The host hasn’t opened this demo room yet.',
  demo_account_used:
    'Your account has used its free demo. To demo sooner, plan a new demo at €5.',
  channel_not_linked:
    'This channel is not linked here. Link it on the channel page.',
  channel_not_found: 'This channel no longer exists. Pick another channel.',
  channel_forbidden:
    'You can’t stream to this channel. Ask its owner to link it here.',
  stream_key_unreadable: 'We could not use the saved key. Paste it again.',
  caption_not_found: 'This person has no caption on this show yet.',
  vertical_destination_missing:
    'To also stream vertical, add a vertical stream key on the channel page or paste one.',
  ask_page_not_found: 'This Ask page is unavailable.',
  ask_handle_unavailable: 'That Ask page handle is already taken. Try another.',
  show_slug_unavailable:
    'This show URL is already used on this Ask page. Pick another one.',
};

/** create_show's limit_reached names its limit (`error.limit`, slice 5 goldens error_limit_*.json). */
const LIMIT_TEXT: Record<string, string> = {
  notStarted:
    'You already have 20 shows that have not started. Delete a plan, or wait until one starts.',
  perDay: 'You created 50 shows today (UTC). Try again tomorrow.',
  moves: 'The start time can’t be changed again.',
};

/** The machine code of an AskStage refusal: `err.error.error.code`, if it is one we know. */
export function errorCode(err: unknown): QnastageErrorCode | undefined {
  const code = (err as { error?: { error?: { code?: unknown } } })?.error?.error
    ?.code;
  return typeof code === 'string' && code in ERROR_TEXT
    ? (code as QnastageErrorCode)
    : undefined;
}

/** A viewer_limit refusal: a demo allows 2 viewers, any other show 20. */
export function viewerLimitText(demo: boolean): string {
  return demo
    ? 'A demo can have up to 2 viewers.'
    : 'A show can have up to 20 viewers.';
}

/** The page's text for a refusal, or `fallback` when the outcome is unknown. */
export function errorText(err: unknown, fallback: string): string {
  const code = errorCode(err);
  if (code === 'demo_pool_full' || code === 'demo_account_used') {
    const body = (err as { error?: { error?: Record<string, unknown> } })?.error
      ?.error;
    const at = demoRefusalTime(
      body?.[code === 'demo_pool_full' ? 'nextFreeAt' : 'nextEligibleAt'],
    );
    return at
      ? code === 'demo_pool_full'
        ? `All the free demos are taken for now. The next one frees at ${at}. To demo sooner, plan a new demo at €5.`
        : `Your account has used its free demo. It can have another on ${at}. To demo sooner, plan a new demo at €5.`
      : ERROR_TEXT[code];
  }
  if (code === 'limit_reached') {
    const limit = (err as { error?: { error?: { limit?: unknown } } })?.error
      ?.error?.limit;
    if (typeof limit === 'string' && LIMIT_TEXT[limit])
      return LIMIT_TEXT[limit];
  }
  return code ? ERROR_TEXT[code] : fallback;
}

function demoRefusalTime(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const t = new Date(value);
  return Number.isNaN(t.getTime())
    ? undefined
    : t.toLocaleString(undefined, {
        day: 'numeric',
        month: 'short',
        hour: '2-digit',
        minute: '2-digit',
      });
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
