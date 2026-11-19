// Applies a public page's <title>, description, Open Graph tags, robots and
// canonical link to <head>, and restores index.html's defaults when the page
// is left. Shared by the show page and the question page; the values come
// from the pure rules in show-meta.ts.

import { Meta, Title } from '@angular/platform-browser';
import {
  SHOW_META_IMAGE,
  SITE_META_DEFAULTS,
  type ShowMeta,
} from './show-meta';

export interface HeadServices {
  readonly title: Title;
  readonly meta: Meta;
  readonly document: Document;
}

export function applyPageMeta(h: HeadServices, m: ShowMeta): void {
  h.title.setTitle(m.title);
  const tags: readonly (readonly ['name' | 'property', string, string])[] = [
    ['name', 'description', m.description],
    ['property', 'og:title', m.title],
    ['property', 'og:description', m.description],
    ['property', 'og:url', m.url],
    ['property', 'og:type', 'website'],
    ['property', 'og:image', SHOW_META_IMAGE],
    ['name', 'twitter:card', 'summary_large_image'],
  ];
  for (const [attr, key, content] of tags)
    h.meta.updateTag({ [attr]: key, content }, `${attr}="${key}"`);
  if (m.noindex) h.meta.updateTag({ name: 'robots', content: 'noindex' });
  else h.meta.removeTag('name="robots"');
  let link = h.document.head.querySelector<HTMLLinkElement>(
    'link[rel="canonical"]',
  );
  if (!m.canonical) {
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

/** Leaving a public page: index.html's defaults come back, and nothing of it stays in <head>. */
export function resetPageMeta(h: HeadServices): void {
  h.title.setTitle(SITE_META_DEFAULTS.title);
  const d = SITE_META_DEFAULTS.description;
  h.meta.updateTag({ name: 'description', content: d }, 'name="description"');
  h.meta.updateTag(
    { property: 'og:title', content: SITE_META_DEFAULTS.title },
    'property="og:title"',
  );
  h.meta.updateTag(
    { property: 'og:description', content: d },
    'property="og:description"',
  );
  h.meta.removeTag('property="og:url"');
  h.meta.removeTag('name="robots"');
  h.document.head.querySelector('link[rel="canonical"]')?.remove();
  // The edge's JSON-LD (head.mjs) describes the page it rendered only.
  h.document.head
    .querySelectorAll('script[type="application/ld+json"]')
    .forEach((s) => s.remove());
}
