// The planning screens' text for a refusal, by its code. Every code uses the
// shared table (../api-errors.ts, which never says "space"); the planning
// routes give `show_not_found` their own meaning, and Publish and Cancel give
// `invalid_state` theirs.

import { errorCode, errorText } from '../api-errors';

/** The step a refusal answered, when its meaning depends on it. */
export type PlanningStep = 'publish' | 'cancel';

// The planning routes answer 404 to everyone who is not an owner or admin of
// the Space, and for a plan that was deleted or published meanwhile.
const NO_SUCH_SHOW = 'No such show. It may have been deleted or published.';

const INVALID_STATE: Record<PlanningStep, string> = {
  publish:
    'This show can no longer be published. Reload the page to see where it is now.',
  // cancel_show's 409: a plan (deleted, not cancelled), a show that is live
  // or ended, or a show that is not a free text show.
  cancel:
    'Only a published free text show that has not started can be cancelled.',
};

const NOT_FOUND: Record<PlanningStep, string> = {
  publish: NO_SUCH_SHOW,
  cancel: 'No such show, or you cannot manage it.',
};

/** The planning screens' text for a refusal, or `fallback` when the outcome is unknown. */
export function planningErrorText(
  err: unknown,
  fallback: string,
  step?: PlanningStep,
): string {
  const code = errorCode(err);
  if (code === 'show_not_found') return step ? NOT_FOUND[step] : NO_SUCH_SHOW;
  if (code === 'invalid_state' && step) return INVALID_STATE[step];
  return errorText(err, fallback);
}

/** True for the 404 a non-admin, a deleted plan or a published show gets. */
export function isNoSuchShow(err: unknown): boolean {
  return errorCode(err) === 'show_not_found';
}

/** True for cancel_show's 409 on a show in a state it does not take. */
export function isInvalidState(err: unknown): boolean {
  return errorCode(err) === 'invalid_state';
}
