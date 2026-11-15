// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { myQuestionRows, waitingCount } from './my-questions';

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
    expect(rows).toEqual([{ id: 'x', status: 'later', label: 'Sent' }]);
  });
});
