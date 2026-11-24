import { describe, expect, it } from 'vitest';
import {
  capLabels,
  clockWarning,
  countdownText,
  remainingMs,
  warningText,
} from './show-clock';

const LIVE = '2026-11-19T10:00:00Z';
const at = (min: number, sec = 0) =>
  Date.parse(LIVE) + min * 60_000 + sec * 1000;

describe('the live countdown', () => {
  it('counts down from liveAt plus the granted minutes', () => {
    const clock = { liveAt: LIVE, grantedMinutes: 10 };
    expect(remainingMs(clock, at(0))).toBe(600_000);
    expect(remainingMs(clock, at(4, 30))).toBe(330_000);
    expect(remainingMs(clock, at(12))).toBe(0);
  });
  it('has nothing to count without both fields', () => {
    expect(remainingMs({}, 0)).toBeUndefined();
    expect(remainingMs({ liveAt: LIVE }, 0)).toBeUndefined();
    expect(remainingMs({ liveAt: 'x', grantedMinutes: 10 }, 0)).toBeUndefined();
    expect(remainingMs({ liveAt: LIVE, grantedMinutes: 0 }, 0)).toBeUndefined();
  });
  it('writes minutes and seconds, and hours when there are some', () => {
    expect(countdownText(605_000)).toBe('10:05');
    expect(countdownText(59_001)).toBe('1:00');
    expect(countdownText(1)).toBe('0:01');
    expect(countdownText(0)).toBe('0:00');
    expect(countdownText(7_323_000)).toBe('2:02:03');
  });
});

describe('the warnings', () => {
  it('warns a demo at 5 and 2 minutes', () => {
    expect(clockWarning(6 * 60_000, true)).toBeUndefined();
    expect(clockWarning(5 * 60_000, true)).toBe('first');
    expect(clockWarning(2 * 60_000 + 1, true)).toBe('first');
    expect(clockWarning(2 * 60_000, true)).toBe('final');
    expect(clockWarning(0, true)).toBe('over');
  });
  it('warns a regular show at 10 and 2 minutes', () => {
    expect(clockWarning(11 * 60_000, false)).toBeUndefined();
    expect(clockWarning(10 * 60_000, false)).toBe('first');
    expect(clockWarning(5 * 60_000, false)).toBe('first');
    expect(clockWarning(2 * 60_000, false)).toBe('final');
  });
  it('says the minutes that apply', () => {
    expect(warningText('first', true)).toContain('5 minutes left');
    expect(warningText('first', false)).toContain('10 minutes left');
    expect(warningText('final', true)).toContain('2 minutes left');
    expect(warningText('over', true)).toContain('ending');
    expect(warningText(undefined, true)).toBeUndefined();
  });
});

describe('the demo caps', () => {
  it('labels what is left', () => {
    expect(capLabels({ videoQuestionsLeft: 1, guestsLeft: 0 })).toEqual({
      videoQuestions: 'Video questions: 1 of 2 left',
      guests: 'Guests on air: 0 of 2 left',
      guestsReason: 'A demo can have 2 guests on air. Both have been on air.',
    });
  });
  it('gives a reason only for a cap that is used up', () => {
    const full = capLabels({ videoQuestionsLeft: 2, guestsLeft: 2 });
    expect(full.videoQuestionsReason).toBeUndefined();
    expect(full.guestsReason).toBeUndefined();
    expect(
      capLabels({ videoQuestionsLeft: 0, guestsLeft: 2 }).videoQuestionsReason,
    ).toContain('2 video questions');
  });
});
