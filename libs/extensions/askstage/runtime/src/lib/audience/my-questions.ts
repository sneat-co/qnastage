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

/** One answer as the page holds it: with the `removed` value when it was asked for. */
export interface HeldMyQuestions {
  readonly answer: MyQuestionsAnswer;
  readonly askedAtRemoved: number;
}

export function myQuestionRows(
  held: HeldMyQuestions | undefined,
  removedNow: number,
): MyQuestionRow[] {
  if (!held) return [];
  const fresh = held.askedAtRemoved >= removedNow;
  return held.answer.questions.map((q: MyQuestion) => ({
    id: q.id,
    status: q.status,
    label: LABELS[q.status] ?? 'Sent',
    ...(q.status === 'pending' && fresh && q.text !== undefined
      ? { text: q.text }
      : {}),
  }));
}

/** Waiting questions as the server counts them (the limit is the server's, M4). */
export function waitingCount(
  held: HeldMyQuestions | undefined,
): number | undefined {
  return held?.answer.questions.filter((q) => q.status === 'pending').length;
}
