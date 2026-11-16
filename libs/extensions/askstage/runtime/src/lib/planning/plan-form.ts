// Pure pieces of the plan forms: the bounds the server checks (slice 5:
// title 1–100 bytes, description at most 5,000 bytes, UTF-8) and the
// request ID that makes a create safe to repeat.

import { MAX_SHOW_LANGUAGES } from './show-languages';

export const TITLE_MAX_BYTES = 100;
export const AGENDA_MAX_BYTES = 5000;

export function utf8Bytes(s: string): number {
  return new TextEncoder().encode(s).length;
}

/**
 * What is left of a field, in bytes as the server counts them, shown to
 * people as characters (review finding 5): "12 characters left". Emoji and
 * accented letters use up more than one.
 */
export function leftText(value: string, maxBytes: number): string {
  const left = maxBytes - utf8Bytes(value.trim());
  if (left < 0) return `${-left} character${left === -1 ? '' : 's'} too many`;
  return `${left} character${left === 1 ? '' : 's'} left`;
}

export interface PlanDraft {
  readonly title: string;
  readonly description: string;
  /** Left out where the form has no language choice. */
  readonly languages?: readonly string[];
}

/** What stops the draft from being sent, in the form's own words; empty when it can be sent. */
export function planProblems(d: PlanDraft): string[] {
  const problems: string[] = [];
  const title = d.title.trim();
  if (!title) problems.push('Give the show a title.');
  else if (utf8Bytes(title) > TITLE_MAX_BYTES)
    problems.push('The title is too long. Shorten it a little.');
  if (utf8Bytes(d.description.trim()) > AGENDA_MAX_BYTES)
    problems.push('The agenda is too long. Shorten it a little.');
  if (d.languages) {
    if (!d.languages.length) problems.push('Choose at least one language.');
    else if (d.languages.length > MAX_SHOW_LANGUAGES)
      problems.push(`Choose at most ${MAX_SHOW_LANGUAGES} languages.`);
  }
  return problems;
}

const ALPHABET = 'abcdefghijklmnopqrstuvwxyz0123456789';

/**
 * A request ID for one create: 20 characters (the server takes 16–64). Drawn
 * once per form; every retry of that form sends the same one, so a lost
 * answer never makes a second plan.
 */
export function newPlanRequestID(
  random: (n: number) => Uint8Array = (n) =>
    crypto.getRandomValues(new Uint8Array(n)),
): string {
  return Array.from(random(20), (b) => ALPHABET[b % ALPHABET.length]).join('');
}
