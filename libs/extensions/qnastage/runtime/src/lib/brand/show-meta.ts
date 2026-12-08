// The public show page's <title>, description and Open Graph tags. Pure, so
// the rules are unit-tested; the page applies them with Angular's Title and
// Meta services. The app renders in the browser only, so crawlers that run
// JavaScript see these; link-preview bots that do not run it see the
// defaults in index.html.

export interface ShowMetaInput {
  readonly code?: string;
  readonly handle?: string;
  readonly slug?: string;
  readonly title?: string;
  readonly description?: string;
  readonly state?: string;
  /**
   * The show's visibility. Only an explicitly `public` show is for search
   * engines; every other value, and none, is noindex. Shows are `unlisted`
   * today, so every show page is noindex until a public level exists.
   */
  readonly visibility?: 'public' | 'unlisted';
  /** No show answers to the code. */
  readonly notFound: boolean;
}

export interface ShowMeta {
  readonly title: string;
  readonly description: string;
  readonly url: string;
  /** Only a public, non-planning show is for search engines. */
  readonly noindex: boolean;
  /** Only an indexable page has a canonical link (`<link rel="canonical">`). */
  readonly canonical: boolean;
}

/** index.html's defaults, restored when the show page is left. Keep them in step. */
export const SITE_META_DEFAULTS = {
  title: 'AskStage.TV',
  description:
    'Ask and upvote questions for a live Ask Me Anything (AMA) video show on AskStage.TV.',
} as const;

export const SHOW_META_SUFFIX = ' · AskStage.TV';
export const SHOW_META_DESCRIPTION_MAX = 160;
export const SHOW_META_IMAGE = 'https://askstage.tv/assets/og.jpg';

function clip(s: string, max: number): string {
  const one = s.replace(/\s+/g, ' ').trim();
  const chars = Array.from(one);
  return chars.length <= max
    ? one
    : chars
        .slice(0, max - 1)
        .join('')
        .trimEnd() + '…';
}

export function showMeta(input: ShowMetaInput): ShowMeta {
  const url =
    input.handle && input.slug
      ? `https://askstage.tv/ask/${input.handle}/${input.slug}`
      : `https://askstage.tv/shows/`;
  if (input.notFound) {
    return {
      title: 'Show not found' + SHOW_META_SUFFIX,
      description: 'No AskStage.TV show answers to this address.',
      url,
      noindex: true,
      canonical: false,
    };
  }
  const name = input.title?.trim() || 'Live AMA video show';
  const lead =
    input.state === 'cancelled'
      ? 'Cancelled. '
      : input.state === 'live'
        ? 'Live now. '
        : '';
  const about = input.description?.trim()
    ? input.description
    : `Ask and upvote questions for “${name}”, a live Ask Me Anything (AMA) video show on AskStage.TV.`;
  const hasCanonical = Boolean(input.handle && input.slug);
  const noindex =
    !hasCanonical || input.visibility !== 'public' || input.state === 'planning';
  return {
    title: name + SHOW_META_SUFFIX,
    description: clip(lead + about, SHOW_META_DESCRIPTION_MAX),
    url,
    noindex,
    // A canonical link only on an indexable page: noindex plus canonical mixes signals.
    canonical: !noindex,
  };
}

export const QUESTION_META_TITLE_MAX = 90;

export interface QuestionMetaInput {
  readonly handle: string;
  readonly slug: string;
  readonly questionID: string;
  /** The question endpoint's answer; absent when it did not answer 200. */
  readonly found?: {
    readonly showTitle?: string;
    readonly text: string;
    readonly number?: number;
    /** `/ask/{handle}/{slug}/q/{id}/{qSlug}` from the answer: the canonical path. */
    readonly path: string;
    readonly hasClip: boolean;
  };
}

/**
 * The question page's meta. The endpoint answers 200 only for an aired
 * question of a public show, so a found question is indexable with its
 * canonical path (whatever slug the visitor's URL had); anything else is
 * noindex with no canonical link.
 */
export function questionMeta(input: QuestionMetaInput): ShowMeta {
  const q = input.found;
  if (!q) {
    return {
      title: 'Question not found' + SHOW_META_SUFFIX,
      description: 'This AskStage.TV question is not public.',
      url: `https://askstage.tv/ask/${input.handle}/${input.slug}/q/${input.questionID}`,
      noindex: true,
      canonical: false,
    };
  }
  const show = q.showTitle?.trim() || 'a live AMA video show';
  const about =
    `${q.number ? `Question ${q.number}` : 'A question'} from “${show}” on AskStage.TV` +
    (q.hasClip ? ': watch the answer. ' : '. ') +
    q.text;
  return {
    title: clip(q.text, QUESTION_META_TITLE_MAX) + SHOW_META_SUFFIX,
    description: clip(about, SHOW_META_DESCRIPTION_MAX),
    url: `https://askstage.tv${q.path}`,
    noindex: false,
    canonical: true,
  };
}
