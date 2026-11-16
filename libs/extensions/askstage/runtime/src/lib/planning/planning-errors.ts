// The planning screens' text for a refusal, by its code. Every code uses the
// shared table (../api-errors.ts, which never says "space"); the planning
// routes give `show_not_found` their own meaning, and Publish, Cancel and the
// three date steps give their refusals theirs (DATE_TEXT).

import { errorCode, errorText } from '../api-errors';

/** The step a refusal answered, when its meaning depends on it. */
export type PlanningStep =
  'publish' | 'cancel' | 'set-date' | 'change-date' | 'remove-date';

/** The date steps (set_show_date, change_show_date, remove_show_date). */
export type DateStep = Extract<
  PlanningStep,
  'set-date' | 'change-date' | 'remove-date'
>;

/**
 * The date steps' own sentences, by refusal code: every 409 the three routes
 * answer (contract goldens error_already_dated, error_no_calendar_entry,
 * error_limit_moves, error_date_frozen), their 400 and the unwired calendar's
 * 503. `limit_reached` here is always change_show_date's `moves`.
 */
export const DATE_TEXT: Readonly<
  Record<DateStep, Readonly<Record<string, string>>>
> = {
  'set-date': {
    already_dated:
      'This show already has a date. Reload the page to see it, then change it if you need to.',
    invalid_state:
      'This show is no longer a plan, so its date can’t be set here. Reload the page to see where it is now.',
    bad_request: 'Pick a start in the future and a length of up to a week.',
    unavailable: 'Dates can’t be saved right now. Try again in a few minutes.',
  },
  'change-date': {
    no_calendar_entry:
      'This show has no date to change any more. Reload the page and set one.',
    limit_reached:
      'The start has already moved twice since the show was published, so it can’t move again. You can still change the length.',
    invalid_state:
      'The date can’t change any more: the show is live, has ended or was cancelled.',
    bad_request: 'Pick a start in the future and a length of up to a week.',
    unavailable: 'Dates can’t be saved right now. Try again in a few minutes.',
  },
  'remove-date': {
    invalid_state:
      'A published show keeps its date. Change it instead, or cancel the show.',
    unavailable:
      'The date can’t be removed right now. Try again in a few minutes.',
  },
};

// The planning routes answer 404 to everyone who is not an owner or admin of
// the Space, and for a plan that was deleted or published meanwhile.
const NO_SUCH_SHOW = 'No such show. It may have been deleted or published.';

const INVALID_STATE: Record<'publish' | 'cancel', string> = {
  publish:
    'This show can no longer be published. Reload the page to see where it is now.',
  // cancel_show's 409: a plan (deleted, not cancelled), a show that is live
  // or ended, or a show that is not a free text show.
  cancel:
    'Only a published free text show that has not started can be cancelled.',
};

const NOT_FOUND: Partial<Record<PlanningStep, string>> = {
  publish: NO_SUCH_SHOW,
  cancel: 'No such show, or you cannot manage it.',
  'change-date':
    'This show no longer exists, or you can no longer manage it.',
};

/** The planning screens' text for a refusal, or `fallback` when the outcome is unknown. */
export function planningErrorText(
  err: unknown,
  fallback: string,
  step?: PlanningStep,
): string {
  const code = errorCode(err);
  if (code === 'show_not_found')
    return (step && NOT_FOUND[step]) || NO_SUCH_SHOW;
  if (step === 'publish' || step === 'cancel') {
    if (code === 'invalid_state') return INVALID_STATE[step];
  } else if (step && code && DATE_TEXT[step][code])
    return DATE_TEXT[step][code];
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
