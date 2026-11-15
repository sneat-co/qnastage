// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  charCount,
  isTryAgain,
  newRequestID,
  questionProblems,
  SHOW_CODE_PATTERN,
  submissionFor,
  tryAgainDelayMs,
} from './question-form';

describe('question limits (decision 4)', () => {
  it('counts characters as the server does: code points after trimming', () => {
    expect(charCount('  héllo 👋 ')).toBe(7);
  });

  it('accepts 300 characters and a 40-character name, refuses more', () => {
    expect(questionProblems('a'.repeat(300), 'n'.repeat(40))).toEqual([]);
    expect(questionProblems('a'.repeat(301), 'n'.repeat(41))).toEqual([
      'text-long',
      'name-long',
    ]);
  });

  it('m2: 300 emoji are 300 characters, not 600 UTF-16 units', () => {
    expect(questionProblems('👋'.repeat(300), '😀'.repeat(40))).toEqual([]);
  });

  it('refuses empty text and name', () => {
    expect(questionProblems('  ', ' ')).toEqual(['text-empty', 'name-empty']);
  });
});

describe('M5: one request ID per question across retries', () => {
  it('keeps the same ID and payload while text and name are unchanged', () => {
    let n = 0;
    const id = () => `id${++n}`;
    const first = submissionFor(undefined, 'q', 'Ann', id);
    expect(first).toEqual({ requestID: 'id1', text: 'q', displayName: 'Ann' });
    expect(submissionFor(first, 'q', 'Ann', id)).toBe(first);
    expect(submissionFor(first, 'q2', 'Ann', id).requestID).toBe('id2');
    expect(submissionFor(first, 'q', 'Bo', id).requestID).toBe('id3');
  });
});

describe('m8: automatic "try again"', () => {
  it('repeats only a 429 or 503, after 1 to 3 s', () => {
    expect(isTryAgain({ status: 503 })).toBe(true);
    expect(isTryAgain({ status: 429 })).toBe(true);
    expect(isTryAgain({ status: 409 })).toBe(false);
    expect(isTryAgain(new Error('x'))).toBe(false);
    expect(isTryAgain(undefined)).toBe(false);
    expect(tryAgainDelayMs(() => 0)).toBe(1000);
    expect(tryAgainDelayMs(() => 0.9999)).toBe(2999);
  });
});

describe('request IDs and show codes', () => {
  it('draws a 16-character request ID', () => {
    expect(newRequestID()).toMatch(/^[a-z0-9]{16}$/);
    expect(newRequestID(() => 0)).toBe('a'.repeat(16));
  });

  it('matches the Sheet D alphabet only', () => {
    expect(SHOW_CODE_PATTERN.test('k7f2xm')).toBe(true);
    expect(SHOW_CODE_PATTERN.test('k7f2xa')).toBe(false);
    expect(SHOW_CODE_PATTERN.test('k7f2x')).toBe(false);
  });
});
