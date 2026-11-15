// The typed-question limits of decision 4 (approved 2026-11-14), checked on
// the page before sending; the server checks them again (facade4askstage
// SubmitQuestionRequest.validate).

import {
  DISPLAY_NAME_MAX_CHARS,
  QUESTION_TEXT_MAX_CHARS,
} from '../board/board-answers';

/** Characters as the server counts them (Unicode code points, after trimming). */
export function charCount(s: string): number {
  return [...s.trim()].length;
}

export type QuestionProblem =
  'text-empty' | 'text-long' | 'name-empty' | 'name-long';

/**
 * The checks the page can make by itself. The three-waiting limit is NOT
 * here (review M4): only the server knows how many of this person's
 * questions are waiting, so the page shows the server's refusal instead.
 */
export function questionProblems(
  text: string,
  name: string,
): QuestionProblem[] {
  const out: QuestionProblem[] = [];
  const t = charCount(text);
  const n = charCount(name);
  if (t === 0) out.push('text-empty');
  if (t > QUESTION_TEXT_MAX_CHARS) out.push('text-long');
  if (n === 0) out.push('name-empty');
  if (n > DISPLAY_NAME_MAX_CHARS) out.push('name-long');
  return out;
}

/** A random request ID for one submit (Appendix A: the question ID is derived from it). */
export function newRequestID(random: () => number = Math.random): string {
  const alphabet = 'abcdefghijklmnopqrstuvwxyz0123456789';
  let s = '';
  for (let i = 0; i < 16; i++)
    s += alphabet[Math.floor(random() * alphabet.length)];
  return s;
}

/** One question being sent: the same request ID and payload on every retry (T1, review M5). */
export interface Submission {
  readonly requestID: string;
  readonly text: string;
  readonly displayName: string;
}

/**
 * The submission to send now: the previous one again if its text and name are
 * unchanged (a retry after an unknown outcome), otherwise a new one. The
 * caller forgets the previous one after a confirmed send.
 */
export function submissionFor(
  prev: Submission | undefined,
  text: string,
  displayName: string,
  newID: () => string = newRequestID,
): Submission {
  if (prev && prev.text === text && prev.displayName === displayName)
    return prev;
  return { requestID: newID(), text, displayName };
}

/** Answers the page repeats by itself after 1–3 s (Appendix A: "try again"; one a second). */
export function isTryAgain(err: unknown): boolean {
  const status = (err as { status?: number })?.status;
  return status === 429 || status === 503;
}

/** The 1–3 s wait before an automatic repeat. */
export function tryAgainDelayMs(random: () => number = Math.random): number {
  return 1000 + Math.floor(random() * 2000);
}

/** Show codes: 6 characters from the digits 2–9 and consonants (Sheet D). */
export const SHOW_CODE_PATTERN = /^[2-9bcdfghjkmnpqrstvwxz]{6}$/;

/** Accepts "k7f2xm", "askstage.tv/k7f2xm" or a full link; returns the code or undefined. */
export function showCodeFrom(input: string): string | undefined {
  const last = input.trim().toLowerCase().replace(/\/+$/, '').split('/').pop() ?? '';
  return SHOW_CODE_PATTERN.test(last) ? last : undefined;
}
