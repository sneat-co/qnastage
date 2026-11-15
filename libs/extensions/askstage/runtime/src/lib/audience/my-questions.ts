// "Your questions" on the audience page, built ONLY from the server's
// signed-in "my questions" answer (review B1). Nothing the visitor typed is
// kept after a send, and absence from the public list never means
// "waiting": rejected and hidden questions are absent too.
//
// Privacy: an own question's text is shown only while the server says it is
// pending (approved questions are read from the public list, through P1), and
// only from an answer asked for after the page's latest `removed` value, so
// an answer from before a hide can never bring text back.

import type {
  MyQuestion,
  MyQuestionsAnswer,
  MyQuestionStatus,
} from './audience-source';

export interface MyQuestionRow {
  readonly id: string;
  readonly status: MyQuestionStatus;
  /** Present only for a pending question from a fresh enough answer. */
  readonly text?: string;
  readonly label: string;
  /** The author can still withdraw it (T4c): not yet withdrawn, declined or hidden. */
  readonly withdrawable: boolean;
}

const LABELS: Record<MyQuestionStatus, string> = {
  pending: 'Waiting for approval',
  approved: 'Approved: on the list',
  presenting: 'On air now',
  finished: 'Answered',
  // Owner 2026-11-15 (07:24Z): declined and hidden read the same, with no
  // reason, so a hide caused by a report is never revealed. Neither counts
  // as waiting, so the slot is free at once.
  rejected: 'Not picked for this show',
  hidden: 'Not picked for this show',
  withdrawn: 'Withdrawn',
};

/** An approved, on-air or answered question the author withdrew: the server keeps the status and erases the text. */
const REMOVED_LABEL = 'Removed at your request';

const WITHDRAWABLE: ReadonlySet<MyQuestionStatus> = new Set([
  'pending',
  'approved',
  'presenting',
  'finished',
]);

/** One answer as the page holds it: with the `removed` value when it was asked for. */
export interface HeldMyQuestions {
  readonly answer: MyQuestionsAnswer;
  readonly askedAtRemoved: number;
}

/**
 * `withdrawnHere`: questions this page withdrew. The server answers a waiting
 * one `withdrawn` (#15); one withdrawn after approval keeps its approved,
 * presenting or finished status with the text erased, so the page labels
 * those "Removed at your request". A stored `rejected` ALWAYS means a
 * moderator declined it (VM ruling 2026-11-15: nothing is live, so there are
 * no pre-#15 records) and reads as declined, never "Withdrawn".
 */
export function myQuestionRows(
  held: HeldMyQuestions | undefined,
  removedNow: number,
  withdrawnHere: ReadonlySet<string> = new Set(),
): MyQuestionRow[] {
  if (!held) return [];
  const fresh = held.askedAtRemoved >= removedNow;
  return held.answer.questions.map((q: MyQuestion) => {
    const mine = withdrawnHere.has(q.id);
    const label = !mine
      ? (LABELS[q.status] ?? 'Sent')
      : q.status === 'pending' || q.status === 'withdrawn'
        ? LABELS.withdrawn
        : q.status === 'rejected' || q.status === 'hidden'
          ? LABELS[q.status]
          : REMOVED_LABEL;
    return {
      id: q.id,
      status: q.status,
      label,
      withdrawable: !mine && WITHDRAWABLE.has(q.status),
      ...(!mine && q.status === 'pending' && fresh && q.text !== undefined
        ? { text: q.text }
        : {}),
    };
  });
}

/** Waiting questions as the server counts them (the limit is the server's, M4). */
export function waitingCount(
  held: HeldMyQuestions | undefined,
): number | undefined {
  return held?.answer.questions.filter((q) => q.status === 'pending').length;
}

/**
 * The held answer after this page's withdrawal was confirmed: the question
 * takes the server's answer status and loses its text at once (privacy: the
 * text is never shown again, even before the next read).
 */
export function afterWithdraw(
  held: HeldMyQuestions | undefined,
  id: string,
  status: MyQuestionStatus,
): HeldMyQuestions | undefined {
  if (!held) return held;
  return {
    ...held,
    answer: {
      questions: held.answer.questions.map((q) =>
        q.id === id ? { id: q.id, status } : q,
      ),
    },
  };
}
