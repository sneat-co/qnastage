// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  charCount,
  newRequestID,
  questionProblems,
  SHOW_CODE_PATTERN,
  submissionFor,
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
