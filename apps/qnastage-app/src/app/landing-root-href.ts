const LANDING_LOCALE_PATHS: Readonly<Record<string, string>> = {
  de: '/de/',
  es: '/es/',
  fr: '/fr/',
  'pt-br': '/pt-br/',
  ru: '/ru/',
};

function readQueryLang(search?: string): string {
  if (typeof search === 'string') {
    return new URLSearchParams(search).get('lang')?.trim() || '';
  }
  if (typeof window !== 'undefined' && window.location) {
    return new URLSearchParams(window.location.search).get('lang')?.trim() || '';
  }
  return '';
}

function readStoredLang(storage?: Pick<Storage, 'getItem'> | null): string {
  try {
    const store =
      storage !== undefined
        ? storage
        : typeof localStorage !== 'undefined'
          ? localStorage
          : null;
    return store?.getItem('sneat.lang')?.trim() || '';
  } catch {
    return '';
  }
}

/**
 * Returns the root landing-page href ('/' or '/<locale>/') respecting the
 * current language from ?lang= (passed by qnastage.tv links) or
 * localStorage['sneat.lang'] (saved by the site language selector).
 * Use with a plain document [href] so the Angular router does not intercept it.
 */
export function landingRootHref(options?: {
  queryLang?: string | null;
  search?: string;
  storage?: Pick<Storage, 'getItem'> | null;
}): string {
  const raw =
    options?.queryLang?.trim() ||
    readQueryLang(options?.search) ||
    readStoredLang(options?.storage);
  return LANDING_LOCALE_PATHS[raw.toLowerCase()] ?? '/';
}

/**
 * Returns a localized marketing page href (e.g. 'pricing/' -> '/de/pricing/').
 */
export function landingPageHref(
  relativePath: string,
  options?: {
    queryLang?: string | null;
    search?: string;
    storage?: Pick<Storage, 'getItem'> | null;
  },
): string {
  const clean = relativePath.replace(/^\/+/, '');
  return landingRootHref(options) + clean;
}
