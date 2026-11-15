// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { charCount, newRequestID, questionProblems, SHOW_CODE_PATTERN } from './question-form';

describe('question limits (decision 4)', () => {
  it('counts characters as the server does: code points after trimming', () => {
    expect(charCount('  héllo 👋 ')).toBe(7);
  });

  it('accepts 300 characters and a 40-character name, refuses more', () => {
    expect(questionProblems('a'.repeat(300), 'n'.repeat(40), 0)).toEqual([]);
    expect(questionProblems('a'.repeat(301), 'n'.repeat(41), 0)).toEqual(['text-long', 'name-long']);
  });

  it('refuses empty text and name', () => {
    expect(questionProblems('  ', ' ', 0)).toEqual(['text-empty', 'name-empty']);
  });

  it('allows 3 waiting questions per person', () => {
    expect(questionProblems('q', 'n', 2)).toEqual([]);
    expect(questionProblems('q', 'n', 3)).toEqual(['waiting-limit']);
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
