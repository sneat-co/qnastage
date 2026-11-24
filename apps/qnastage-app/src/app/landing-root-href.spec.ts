import { describe, expect, it } from 'vitest';
import { landingPageHref, landingRootHref } from './landing-root-href';

const memStorage = (value: string | null) => ({
  getItem: (key: string) => (key === 'sneat.lang' ? value : null),
});

describe('landingRootHref', () => {
  it('defaults to / for English or unset language', () => {
    expect(landingRootHref({ search: '', storage: memStorage(null) })).toBe('/');
    expect(landingRootHref({ queryLang: 'en', storage: memStorage('de') })).toBe('/');
  });

  it('maps supported locales from queryLang case-insensitively', () => {
    expect(landingRootHref({ queryLang: 'de', storage: memStorage(null) })).toBe('/de/');
    expect(landingRootHref({ queryLang: 'es', storage: memStorage(null) })).toBe('/es/');
    expect(landingRootHref({ queryLang: 'fr', storage: memStorage(null) })).toBe('/fr/');
    expect(landingRootHref({ queryLang: 'pt-BR', storage: memStorage(null) })).toBe('/pt-br/');
    expect(landingRootHref({ queryLang: 'ru', storage: memStorage(null) })).toBe('/ru/');
  });

  it('reads ?lang= from search before localStorage', () => {
    expect(
      landingRootHref({ search: '?tier=0&lang=fr', storage: memStorage('de') }),
    ).toBe('/fr/');
  });

  it('falls back to localStorage sneat.lang when query param is absent', () => {
    expect(
      landingRootHref({ search: '', storage: memStorage('pt-BR') }),
    ).toBe('/pt-br/');
  });

  it('falls back to / for unsupported language codes', () => {
    expect(
      landingRootHref({ queryLang: 'ja', storage: memStorage(null) }),
    ).toBe('/');
  });

  it('builds localized marketing page hrefs', () => {
    expect(
      landingPageHref('pricing/', { queryLang: 'de', storage: memStorage(null) }),
    ).toBe('/de/pricing/');
    expect(
      landingPageHref('/pricing/', { search: '', storage: memStorage(null) }),
    ).toBe('/pricing/');
  });
});
