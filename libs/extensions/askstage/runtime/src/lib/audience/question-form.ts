// The typed-question limits of decision 4 (approved 2026-11-14), checked on
// the page before sending; the server checks them again (facade4askstage
// SubmitQuestionRequest.validate).

import {
  DISPLAY_NAME_MAX_CHARS,
  QUESTION_TEXT_MAX_CHARS,
  WAITING_QUESTIONS_PER_PERSON,
} from '../board/board-answers';

/** Characters as the server counts them (Unicode code points, after trimming). */
export function charCount(s: string): number {
  return [...s.trim()].length;
}

export type QuestionProblem = 'text-empty' | 'text-long' | 'name-empty' | 'name-long' | 'waiting-limit';

export function questionProblems(text: string, name: string, waiting: number): QuestionProblem[] {
  const out: QuestionProblem[] = [];
  const t = charCount(text);
  const n = charCount(name);
  if (t === 0) out.push('text-empty');
  if (t > QUESTION_TEXT_MAX_CHARS) out.push('text-long');
  if (n === 0) out.push('name-empty');
  if (n > DISPLAY_NAME_MAX_CHARS) out.push('name-long');
  if (waiting >= WAITING_QUESTIONS_PER_PERSON) out.push('waiting-limit');
  return out;
}

/** A random request ID for one submit (Appendix A: the question ID is derived from it). */
export function newRequestID(random: () => number = Math.random): string {
  const alphabet = 'abcdefghijklmnopqrstuvwxyz0123456789';
  let s = '';
  for (let i = 0; i < 16; i++) s += alphabet[Math.floor(random() * alphabet.length)];
  return s;
}

/** Show codes: 6 characters from the digits 2–9 and consonants (Sheet D). */
export const SHOW_CODE_PATTERN = /^[2-9bcdfghjkmnpqrstvwxz]{6}$/;

/** Accepts "k7f2xm", "askstage.tv/k7f2xm" or a full link; returns the code or undefined. */
export function showCodeFrom(input: string): string | undefined {
  const last = input.trim().toLowerCase().replace(/\/+$/, '').split('/').pop() ?? '';
  return SHOW_CODE_PATTERN.test(last) ? last : undefined;
}
