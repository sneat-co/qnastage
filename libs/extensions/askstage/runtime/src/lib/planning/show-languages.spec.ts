import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { planProblems } from './plan-form';
import {
  baseCode,
  defaultLanguages,
  languageChoices,
  languageName,
  languagesText,
  MAX_SHOW_LANGUAGES,
  SHOW_LANGUAGE_CODES,
  viewerLocale,
  viewerLocales,
} from './show-languages';

// Vitest runs from the workspace root.
const GO = readFileSync(
  join(process.cwd(), 'backend/dbo4askstage/languages.go'),
  'utf8',
);

afterEach(() => vi.restoreAllMocks());

describe('show languages: the backend contract', () => {
  it('has the backend allow-list, code for code', () => {
    const fields = /strings\.Fields\(`([^`]*)`\)/.exec(GO)?.[1] ?? '';
    expect([...SHOW_LANGUAGE_CODES].sort()).toEqual(
      fields.trim().split(/\s+/).sort(),
    );
  });

  it('has the backend maximum', () => {
    expect(/MaxShowLanguages = (\d+)/.exec(GO)?.[1]).toBe(
      String(MAX_SHOW_LANGUAGES),
    );
  });

  it('refuses a draft with no language or too many', () => {
    const base = { title: 'T', description: '' };
    expect(planProblems({ ...base, languages: ['en'] })).toEqual([]);
    expect(planProblems({ ...base, languages: [] })).toEqual([
      'Choose at least one language.',
    ]);
    expect(
      planProblems({
        ...base,
        languages: ['en', 'de', 'fr', 'es', 'it', 'pt'],
      }),
    ).toEqual(['Choose at most 5 languages.']);
    expect(planProblems(base)).toEqual([]);
  });
});

describe('show languages: names in words, in the viewer locale', () => {
  it('names a code in the given locale', () => {
    expect(languageName('de', 'en')).toBe('German');
    expect(languageName('de', 'de')).toBe('Deutsch');
  });

  it('falls back to the upper-case code when the browser cannot name it', () => {
    expect(languageName('de', 'not a locale!!')).toBe('DE');
  });

  it('lists every allowed language by name, sorted, never as bare codes', () => {
    const choices = languageChoices('en');
    expect(choices).toHaveLength(SHOW_LANGUAGE_CODES.length);
    expect(choices.find((c) => c.code === 'pt')?.name).toBe('Portuguese');
    const names = choices.map((c) => c.name);
    expect(names).toEqual([...names].sort((a, b) => a.localeCompare(b, 'en')));
  });

  it('writes a compact list, empty when none is set', () => {
    expect(languagesText(['en', 'de'], 'en')).toBe('English, German');
    expect(languagesText([], 'en')).toBe('');
    expect(languagesText(undefined, 'en')).toBe('');
  });

  it('reads the viewer locale from the browser', () => {
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('fr-CA');
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['fr-CA', 'en']);
    expect(viewerLocale()).toBe('fr-CA');
    expect(viewerLocales()).toEqual(['fr-CA', 'en']);
  });
});

describe('show languages: the default choice', () => {
  it('takes the first browser language that is in the list, as its base code', () => {
    expect(baseCode(' de-AT ')).toBe('de');
    expect(defaultLanguages(['de-AT', 'en'])).toEqual(['de']);
    expect(defaultLanguages(['xx-YY', 'pt-BR'])).toEqual(['pt']);
  });

  it('falls back to English when none is in the list', () => {
    expect(defaultLanguages(['xx'])).toEqual(['en']);
    expect(defaultLanguages([])).toEqual(['en']);
  });

  it('uses the browser by default', () => {
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['es-MX']);
    expect(defaultLanguages()).toEqual(['es']);
  });
});
