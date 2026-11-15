// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { afterWithdraw, myQuestionRows, waitingCount } from './my-questions';

const held = (askedAtRemoved: number) => ({
  askedAtRemoved,
  answer: {
    questions: [
      { id: 'a', status: 'pending' as const, text: 'my waiting text' },
      { id: 'b', status: 'approved' as const, text: 'must not show' },
      { id: 'c', status: 'hidden' as const, text: 'must not show' },
      { id: 'd', status: 'rejected' as const },
      { id: 'e', status: 'withdrawn' as const },
      { id: 'f', status: 'presenting' as const },
      { id: 'g', status: 'finished' as const },
    ],
  },
});

describe('B1: own questions come from the server only', () => {
  it('shows text only for pending questions; never for approved, hidden or any other status', () => {
    const rows = myQuestionRows(held(5), 5);
    expect(
      rows.filter((r) => r.text !== undefined).map((r) => [r.id, r.text]),
    ).toEqual([['a', 'my waiting text']]);
    expect(rows.map((r) => r.label)).toEqual([
      'Waiting for approval',
      'Approved: on the list',
      'Not picked for this show',
      'Not picked for this show',
      'Withdrawn',
      'On air now',
      'Answered',
    ]);
  });

  it('withholds all own text from an answer asked for before the latest removal', () => {
    expect(myQuestionRows(held(4), 5).some((r) => r.text !== undefined)).toBe(
      false,
    );
    expect(myQuestionRows(held(6), 5)[0].text).toBe('my waiting text');
  });

  it('shows nothing before the first answer, and counts waiting as the server does', () => {
    expect(myQuestionRows(undefined, 0)).toEqual([]);
    expect(waitingCount(undefined)).toBeUndefined();
    expect(waitingCount(held(0))).toBe(1);
  });

  it('labels an unknown status neutrally, without text', () => {
    const rows = myQuestionRows(
      {
        askedAtRemoved: 0,
        answer: {
          questions: [{ id: 'x', status: 'later' as never, text: 't' }],
        },
      },
      0,
    );
    expect(rows).toEqual([
      { id: 'x', status: 'later', label: 'Sent', withdrawable: false },
    ]);
  });
});

describe('N3: withdrawn, by the server and by this page', () => {
  it('server withdrawn reads "Withdrawn"; server rejected reads the neutral declined label', () => {
    const rows = myQuestionRows(
      {
        askedAtRemoved: 0,
        answer: {
          questions: [
            { id: 'w', status: 'withdrawn' },
            { id: 'r', status: 'rejected' },
          ],
        },
      },
      0,
    );
    expect(rows.map((r) => [r.id, r.label])).toEqual([
      ['w', 'Withdrawn'],
      ['r', 'Not picked for this show'],
    ]);
  });

  it('my_questions_withdrawn.json: withdrawn reads "Withdrawn", hidden "Not picked", no text', () => {
    const rows = myQuestionRows(
      {
        askedAtRemoved: 0,
        answer: {
          questions: [
            { id: 'q_1jMykOIaCWDfTXXY5E', status: 'hidden' },
            { id: 'q_E33Bn91eoOzTw8R0zs', status: 'withdrawn' },
          ],
        },
      },
      0,
    );
    expect(rows.map((r) => [r.label, r.text, r.withdrawable])).toEqual([
      ['Not picked for this show', undefined, false],
      ['Withdrawn', undefined, false],
    ]);
  });

  it('labels its own withdrawals by what the author did, whatever status the server keeps', () => {
    const rows = myQuestionRows(
      held(0),
      0,
      new Set(['a', 'b', 'c', 'd', 'f', 'g']),
    );
    expect(rows.map((r) => [r.id, r.label, r.text, r.withdrawable])).toEqual([
      ['a', 'Withdrawn', undefined, false],
      ['b', 'Removed at your request', undefined, false],
      ['c', 'Not picked for this show', undefined, false],
      // `rejected` always means a moderator declined it: never "Withdrawn".
      ['d', 'Not picked for this show', undefined, false],
      ['e', 'Withdrawn', undefined, false],
      ['f', 'Removed at your request', undefined, false],
      ['g', 'Removed at your request', undefined, false],
    ]);
  });

  it('offers withdraw for waiting, approved, on-air and answered questions only', () => {
    expect(
      myQuestionRows(held(0), 0)
        .filter((r) => r.withdrawable)
        .map((r) => r.id),
    ).toEqual(['a', 'b', 'f', 'g']);
  });

  it('afterWithdraw drops the text at once and takes the answer status', () => {
    const h = afterWithdraw(held(0), 'a', 'withdrawn');
    expect(h?.answer.questions[0]).toEqual({ id: 'a', status: 'withdrawn' });
    expect(h?.answer.questions[1].id).toBe('b');
    expect(waitingCount(h)).toBe(0);
    expect(afterWithdraw(undefined, 'a', 'withdrawn')).toBeUndefined();
  });
});
