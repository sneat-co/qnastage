// The planning screens' text for a refusal, by its code. Shared codes use the
// shared table (../api-errors.ts, the route table of the VM's 07:58Z entry);
// the planning routes add their own meaning to two of them and one new code.

import { errorCode, errorText } from '../api-errors';

const PLANNING_TEXT: Record<string, string> = {
  // The planning routes answer 404 to everyone who is not an owner or admin
  // of the Space, and for a plan that was deleted or published meanwhile.
  show_not_found: 'No such show. It may have been deleted or published.',
  // Sheet 1c: a video plan's Publish.
  video_not_available: 'Paid video shows are not available yet.',
};

function rawCode(err: unknown): string | undefined {
  const code = (err as { error?: { error?: { code?: unknown } } })?.error?.error
    ?.code;
  return typeof code === 'string' ? code : undefined;
}

// The shared table names "space"; AskStage never shows that word (owner,
// 2026-11-15 13:49Z), so the planning screens word create_show's limits
// themselves.
const LIMIT_TEXT: Record<string, string> = {
  notStarted:
    'You already have 20 shows not yet started. Delete a plan, or wait until one starts.',
  perDay: 'You created 50 shows today (UTC). Try again tomorrow.',
};

/** The planning screens' text for a refusal, or `fallback` when the outcome is unknown. */
export function planningErrorText(err: unknown, fallback: string): string {
  const code = rawCode(err);
  if (code === 'limit_reached') {
    const limit = (err as { error?: { error?: { limit?: unknown } } })?.error
      ?.error?.limit;
    return (
      (typeof limit === 'string' && LIMIT_TEXT[limit]) ||
      'You have reached the limit of shows.'
    );
  }
  if (code && PLANNING_TEXT[code]) return PLANNING_TEXT[code];
  return errorText(err, fallback);
}

/** True for the 404 a non-admin, a deleted plan or a published show gets. */
export function isNoSuchShow(err: unknown): boolean {
  return errorCode(err) === 'show_not_found';
}
