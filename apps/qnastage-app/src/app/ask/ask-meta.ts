// A creator's Ask page head, set in the browser so in-app navigation matches
// what the edge renders for crawlers and link previews (head.mjs askMeta in
// websites/qnastage.tv/worker): keep the two in step. The public Ask read
// answers only the handle, so the page is named by its @handle.

import type { Meta, Title } from '@angular/platform-browser';

export interface AskMeta {
  readonly title: string;
  readonly description: string;
  readonly url: string;
  readonly image: string;
}

export interface AskHeadServices {
  readonly title: Title;
  readonly meta: Meta;
  readonly document: Document;
}

export const ASK_META_DEFAULTS = {
  title: 'AskStage.TV',
  description:
    'Ask and upvote questions for a live Ask Me Anything (AMA) video show on AskStage.TV.',
} as const;

const SITE = 'https://askstage.tv';
const IMAGE = SITE + '/assets/og.jpg';
const TITLE_MAX = 70;
const DESCRIPTION_MAX = 160;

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

export function askMeta(handle: string): AskMeta {
  const who = '@' + clip(handle, 40);
  return {
    title: clip(`Ask ${who} — live Q&A on AskStage.TV`, TITLE_MAX),
    description: clip(
      `Ask ${who} a question on AskStage.TV. Questions are reviewed first, and approved ones are published on the page.`,
      DESCRIPTION_MAX,
    ),
    url: `${SITE}/ask/${encodeURIComponent(handle)}`,
    image: IMAGE,
  };
}

export function applyAskMeta(h: AskHeadServices, m: AskMeta): void {
  h.title.setTitle(m.title);
  const tags: readonly (readonly ['name' | 'property', string, string])[] = [
    ['name', 'description', m.description],
    ['property', 'og:title', m.title],
    ['property', 'og:description', m.description],
    ['property', 'og:url', m.url],
    ['property', 'og:image', m.image],
    ['name', 'twitter:title', m.title],
    ['name', 'twitter:description', m.description],
  ];
  for (const [attr, key, content] of tags)
    h.meta.updateTag({ [attr]: key, content }, `${attr}="${key}"`);
  let link = h.document.head.querySelector<HTMLLinkElement>(
    'link[rel="canonical"]',
  );
  // The edge's JSON-LD describes the page it rendered: one for another
  // handle (left by an earlier Ask page) goes, this page's stays.
  h.document.head
    .querySelectorAll('script[type="application/ld+json"]')
    .forEach((s) => {
      if (!s.textContent?.includes(JSON.stringify(m.url))) s.remove();
    });
  if (isPreview(h.document)) {
    link?.remove();
    return;
  }
  if (!link) {
    link = h.document.createElement('link');
    link.rel = 'canonical';
    h.document.head.appendChild(link);
  }
  link.href = m.url;
}

/** A preview host (*.workers.dev) is noindex at the edge and never gets a canonical. */
function isPreview(d: Document): boolean {
  return !!d.location?.hostname.endsWith('.workers.dev');
}

/** Leaving the Ask page: index.html's defaults come back and nothing of it stays in <head>. */
export function resetAskMeta(h: AskHeadServices): void {
  const d = ASK_META_DEFAULTS;
  h.title.setTitle(d.title);
  h.meta.updateTag(
    { name: 'description', content: d.description },
    'name="description"',
  );
  h.meta.updateTag(
    { property: 'og:title', content: d.title },
    'property="og:title"',
  );
  h.meta.updateTag(
    { property: 'og:description', content: d.description },
    'property="og:description"',
  );
  h.meta.updateTag(
    { property: 'og:image', content: IMAGE },
    'property="og:image"',
  );
  h.meta.removeTag('property="og:url"');
  h.meta.removeTag('name="twitter:title"');
  h.meta.removeTag('name="twitter:description"');
  h.meta.removeTag('name="robots"');
  h.document.head.querySelector('link[rel="canonical"]')?.remove();
  // The edge's JSON-LD describes the page it rendered only.
  h.document.head
    .querySelectorAll('script[type="application/ld+json"]')
    .forEach((s) => s.remove());
}
