import { describe, expect, it } from 'vitest';
import {
  defaultShowSlug,
  normalizeShowSlug,
  publicAskPagePath,
  publicQuestionPath,
  publicShowDisplay,
  publicShowLivePath,
  publicShowNextPath,
  publicShowPath,
  publicShowUrl,
  studioEditShowPath,
  studioNewShowPath,
  studioPagePath,
  studioShowPath,
  suggestAskHandle,
  validateShowSlug,
} from './show-urls';

describe('show-urls', () => {
  it('formats default show slug as YYYY-MM-DD', () => {
    expect(defaultShowSlug(new Date('2026-12-20T15:30:00Z'))).toBe('2026-12-20');
  });

  it('normalizes and validates editable show slugs', () => {
    expect(normalizeShowSlug('  Friday Q&A! ')).toBe('friday-q-a');
    expect(normalizeShowSlug('2026-12-20')).toBe('2026-12-20');
    expect(validateShowSlug('2026-12-20')).toBeNull();
    expect(validateShowSlug('a')).toContain('at least 2');
    expect(validateShowSlug('a'.repeat(61))).toContain('60 bytes');
    expect(validateShowSlug('live')).toContain('reserved');
    expect(validateShowSlug('next')).toContain('reserved');
    expect(validateShowSlug('q')).toContain('at least 2');
    expect(validateShowSlug('new-show')).toContain('reserved');
  });

  it('autosuggests Ask handles from page titles', () => {
    expect(suggestAskHandle('Alex Got Questions')).toBe('alex-got-questions');
    expect(suggestAskHandle('A')).toBe('');
  });

  it('builds canonical public and Studio URLs without space IDs', () => {
    expect(publicAskPagePath('alex')).toBe('/ask/alex');
    expect(publicShowPath('alex', '2026-12-20')).toBe('/ask/alex/2026-12-20');
    expect(publicShowUrl('alex', '2026-12-20')).toBe(
      'https://askstage.tv/ask/alex/2026-12-20',
    );
    expect(publicShowDisplay('alex', '2026-12-20')).toBe(
      'askstage.tv/ask/alex/2026-12-20',
    );
    expect(publicShowLivePath('alex')).toBe('/ask/alex/live');
    expect(publicShowNextPath('alex')).toBe('/ask/alex/next');
    expect(publicQuestionPath('alex', '2026-12-20', 'q_AbCdEf0123456789xY')).toBe(
      '/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY',
    );
    expect(
      publicQuestionPath('alex', '2026-12-20', 'q_AbCdEf0123456789xY', 'hello'),
    ).toBe('/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY/hello');

    expect(studioPagePath('alex')).toBe('/studio/p/alex');
    expect(studioNewShowPath('alex')).toBe('/studio/p/alex/new-show');
    expect(studioShowPath('alex', 'rc8zf4')).toBe('/studio/p/alex/rc8zf4');
    expect(studioEditShowPath('alex', 'rc8zf4')).toBe(
      '/studio/p/alex/rc8zf4/edit',
    );
  });
});
