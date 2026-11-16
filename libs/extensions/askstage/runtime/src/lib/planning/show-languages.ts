// A show's languages (backend dbo4askstage/languages.go; contract in
// docs/slice10-plan.md): 1 to 5 lower-case ISO 639-1 codes, the first being
// the primary language. The allow-list below is the backend's, word for word;
// show-languages.spec.ts reads the Go file and fails when they drift.
//
// People never see codes: names come from Intl.DisplayNames in the viewer's
// own locale.

export const MAX_SHOW_LANGUAGES = 3;

/** The backend's fixed allow-list of ISO 639-1 codes. */
export const SHOW_LANGUAGE_CODES: readonly string[] = `
  aa ab ae af ak am an ar as av ay az ba be bg bi bm bn bo br bs ca ce ch co
  cr cs cu cv cy da de dv dz ee el en eo es et eu fa ff fi fj fo fr fy ga gd
  gl gn gu gv ha he hi ho hr ht hu hy hz ia id ie ig ii ik io is it iu ja jv
  ka kg ki kj kk kl km kn ko kr ks ku kv kw ky la lb lg li ln lo lt lu lv mg
  mh mi mk ml mn mr ms mt my na nb nd ne ng nl nn no nr nv ny oc oj om or os
  pa pi pl ps pt qu rm rn ro ru rw sa sc sd se sg si sk sl sm sn so sq sr ss
  st su sv sw ta te tg th ti tk tl tn to tr ts tt tw ty ug uk ur uz ve vi vo
  wa wo xh yi yo za zh zu
`
  .trim()
  .split(/\s+/);

const ALLOWED = new Set(SHOW_LANGUAGE_CODES);

/** The viewer's own locale (the browser language), `en` when it has none. */
export function viewerLocale(): string {
  return (typeof navigator !== 'undefined' && navigator.language) || 'en';
}

/** The viewer's browser languages, most preferred first. */
export function viewerLocales(): readonly string[] {
  if (typeof navigator === 'undefined') return [];
  return navigator.languages?.length
    ? navigator.languages
    : navigator.language
      ? [navigator.language]
      : [];
}

/** "de-AT" → "de": the base code the backend stores. */
export function baseCode(tag: string): string {
  return tag.trim().toLowerCase().split(/[-_]/)[0];
}

/** The language's name in words, in the viewer's locale; the upper-case code if the browser cannot name it. */
export function languageName(code: string, locale = viewerLocale()): string {
  try {
    return (
      new Intl.DisplayNames([locale], { type: 'language' }).of(code) ??
      code.toUpperCase()
    );
  } catch {
    return code.toUpperCase();
  }
}

/** Every allowed language, named in the viewer's locale and sorted by name. */
export function languageChoices(
  locale = viewerLocale(),
): readonly { readonly code: string; readonly name: string }[] {
  return SHOW_LANGUAGE_CODES.map((code) => ({
    code,
    name: languageName(code, locale),
  })).sort(
    (a, b) =>
      a.name.localeCompare(b.name, locale) || a.code.localeCompare(b.code),
  );
}

/**
 * A new show's default: the viewer's browser language when the list has it,
 * else English.
 */
export function defaultLanguages(
  browser: readonly string[] = viewerLocales(),
): readonly string[] {
  for (const tag of browser) {
    const code = baseCode(tag);
    if (ALLOWED.has(code)) return [code];
  }
  return ['en'];
}

/** Compact text for a row or a header: "English, German"; empty when none is set. */
export function languagesText(
  codes: readonly string[] | undefined,
  locale = viewerLocale(),
): string {
  return (codes ?? []).map((c) => languageName(c, locale)).join(', ');
}
