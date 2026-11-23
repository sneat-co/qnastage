import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { AMASTAGE_SUPPORT_EMAIL, reportHref } from './report-link';

describe('D22 reportHref', () => {
  it('is off when no inbox is configured', () => {
    expect(reportHref('', 'k7f2xm')).toBeUndefined();
    expect(reportHref('  ', 'k7f2xm', 'q1')).toBeUndefined();
    expect(TestBed.inject(AMASTAGE_SUPPORT_EMAIL)).toBe('');
  });
  it('names the show for the show page', () => {
    expect(reportHref('help@example.test', 'k7f2xm')).toBe(
      'mailto:help@example.test?subject=Report%3A%20show%20k7f2xm',
    );
  });
  it('names the question and the show for a question', () => {
    expect(reportHref('help@example.test', 'k7f2xm', 'q1')).toBe(
      'mailto:help@example.test?subject=Report%3A%20question%20q1%20on%20show%20k7f2xm',
    );
  });
});
