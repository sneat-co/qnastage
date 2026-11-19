// The confirms and refusal texts of Delete and Cancel, shared by the planned
// page and the "My shows" rows.

import type { PlannedShow } from './planning-api';
import type { ConfirmOptions } from './planning-dialogs';
import {
  isInvalidState,
  isNoSuchShow,
  planningErrorText,
} from './planning-errors';

/** Cancel's confirm, worded by the owner (askstage#22). */
export const CANCEL_CONFIRM: ConfirmOptions = {
  header: 'Cancel this show?',
  message:
    'The show page will say Cancelled. Questions will no longer be shown. This cannot be undone.',
  confirmText: 'Cancel show',
  keepText: 'Keep the show',
};

/** Delete's confirm. A plan is deleted, never cancelled: no "cancel" here. */
export function DELETE_CONFIRM(code: string): ConfirmOptions {
  return {
    header: 'Delete this plan?',
    message: `The plan and its link askstage.tv/show/${code} are deleted. This cannot be undone.`,
    confirmText: 'Delete the plan',
    keepText: 'Keep it',
  };
}

/** cancel_show's refusal as a sentence; Delete is offered for a plan. */
export function cancelErrorText(
  err: unknown,
  show: PlannedShow,
): { readonly text: string; readonly offerDelete: boolean } {
  if (isInvalidState(err) && show.state === 'planning')
    return {
      text: 'This show is not published yet, so it is deleted rather than cancelled.',
      offerDelete: true,
    };
  if (isInvalidState(err))
    return {
      text: 'This show cannot be cancelled: it has started or ended, or it is not a free text show.',
      offerDelete: false,
    };
  if (isNoSuchShow(err))
    return {
      text: planningErrorText(err, '', 'cancel'),
      offerDelete: false,
    };
  return {
    text: planningErrorText(
      err,
      'We could not tell whether the show was cancelled. Reload the page to check.',
      'cancel',
    ),
    offerDelete: false,
  };
}
