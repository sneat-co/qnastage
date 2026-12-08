// Canonical public & Studio URL builders and show-slug helpers (zero Space IDs in URLs).

/** Canonical Ask handle & show slug pattern: letters/digits separated by single hyphens. */
export const ASK_SEGMENT_PATTERN = /^[\p{L}\p{Nd}]+(?:-[\p{L}\p{Nd}]+)*$/u;

export const MIN_SHOW_SLUG_BYTES = 2;
export const MAX_SHOW_SLUG_BYTES = 60;

export const RESERVED_SHOW_SLUGS: ReadonlySet<string> = new Set([
  'live',
  'next',
  'q',
  'new',
  'new-show',
  'edit',
  'shows',
  'profile',
  'settings',
  'channels',
  'questions',
]);

export const DYNAMIC_SHOW_TARGETS: ReadonlySet<string> = new Set([
  'live',
  'next',
]);

/** Default show slug: YYYY-MM-DD (UTC date, editable by host). */
export function defaultShowSlug(date: Date = new Date()): string {
  return date.toISOString().slice(0, 10);
}

/**
 * Normalizes raw user input into a lowercase URL slug matching the backend's
 * slugs.Normalize rules (Unicode letters/digits joined by single hyphens).
 */
export function normalizeShowSlug(raw: string): string {
  const lowered = raw.trim().toLowerCase();
  let out = '';
  let dash = false;
  for (const ch of lowered) {
    if (/[\p{L}\p{Nd}]/u.test(ch)) {
      if (dash && out.length > 0) out += '-';
      out += ch;
      dash = false;
    } else if (out.length > 0) {
      dash = true;
    }
  }
  return out;
}

const utf8Encoder = new TextEncoder();

export function utf8ByteLength(s: string): number {
  return utf8Encoder.encode(s).length;
}

/** Validates an editable show slug, returning an error message or null if valid. */
export function validateShowSlug(raw: string): string | null {
  const slug = normalizeShowSlug(raw);
  const bytes = utf8ByteLength(slug);
  if (bytes < MIN_SHOW_SLUG_BYTES) {
    return 'Show URL must be at least 2 characters.';
  }
  if (bytes > MAX_SHOW_SLUG_BYTES) {
    return 'Show URL must be 60 bytes or fewer.';
  }
  if (RESERVED_SHOW_SLUGS.has(slug)) {
    return `"${slug}" is reserved. Pick another show URL.`;
  }
  if (!ASK_SEGMENT_PATTERN.test(slug)) {
    return 'Use letters, numbers, and single hyphens.';
  }
  return null;
}

/** Autosuggests a clean Ask handle from a page title. */
export function suggestAskHandle(title: string): string {
  const slug = normalizeShowSlug(title);
  return slug.length >= MIN_SHOW_SLUG_BYTES ? slug.slice(0, 40) : '';
}

export function publicAskPagePath(handle: string): string {
  return `/ask/${handle}`;
}

export function publicShowPath(handle: string, slug: string): string {
  return `/ask/${handle}/${slug}`;
}

export function publicShowUrl(handle: string, slug: string): string {
  return `https://askstage.tv/ask/${handle}/${slug}`;
}

export function publicShowDisplay(handle: string, slug: string): string {
  return `askstage.tv/ask/${handle}/${slug}`;
}

export function publicShowLivePath(handle: string): string {
  return `/ask/${handle}/live`;
}

export function publicShowNextPath(handle: string): string {
  return `/ask/${handle}/next`;
}

export function publicQuestionPath(
  handle: string,
  showSlug: string,
  questionId: string,
  questionSlug?: string,
): string {
  const base = `/ask/${handle}/${showSlug}/q/${questionId}`;
  return questionSlug ? `${base}/${questionSlug}` : base;
}

export function studioPagePath(handle: string): string {
  return `/studio/p/${handle}`;
}

export function studioNewShowPath(handle: string): string {
  return `/studio/p/${handle}/new-show`;
}

export function studioShowPath(handle: string, code: string): string {
  return `/studio/p/${handle}/${code}`;
}

export function studioEditShowPath(handle: string, code: string): string {
  return `/studio/p/${handle}/${code}/edit`;
}
