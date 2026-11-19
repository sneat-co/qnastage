// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { SHOW_META_DESCRIPTION_MAX, showMeta } from './show-meta';

describe('showMeta', () => {
  it('uses the show title and the agenda for a scheduled show', () => {
    const m = showMeta({
      code: 'k7f2xm',
      title: 'Cooking on a budget',
      description: 'A live hour\n\non cooking well for less.',
      state: 'scheduled',
      visibility: 'public',
      notFound: false,
    });
    expect(m).toEqual({
      title: 'Cooking on a budget · AskStage.tv',
      description: 'A live hour on cooking well for less.',
      url: 'https://askstage.tv/show/k7f2xm',
      noindex: false,
      canonical: true,
    });
  });

  it('falls back to a generic line without an agenda or title', () => {
    const m = showMeta({ code: 'abc', state: 'scheduled', notFound: false });
    expect(m.title).toBe('Live AMA video show · AskStage.tv');
    expect(m.description).toContain('“Live AMA video show”');
  });

  it('keeps a planning preview out of search engines', () => {
    expect(
      showMeta({
        code: 'abc',
        title: 'T',
        state: 'planning',
        visibility: 'public',
        notFound: false,
      }).noindex,
    ).toBe(true);
  });

  it('keeps an unlisted show, or one with no visibility, out of search engines', () => {
    for (const visibility of ['unlisted', undefined] as const) {
      expect(
        showMeta({
          code: 'abc',
          title: 'T',
          state: 'live',
          visibility,
          notFound: false,
        }).noindex,
      ).toBe(true);
    }
  });

  it('leads with the state when cancelled or live', () => {
    expect(
      showMeta({ code: 'a', title: 'T', state: 'cancelled', notFound: false })
        .description,
    ).toMatch(/^Cancelled\. /);
    expect(
      showMeta({ code: 'a', title: 'T', state: 'live', notFound: false })
        .description,
    ).toMatch(/^Live now\. /);
  });

  it('clips a long agenda to the description limit', () => {
    const d = showMeta({
      code: 'a',
      title: 'T',
      description: 'x'.repeat(400),
      notFound: false,
    }).description;
    expect(Array.from(d)).toHaveLength(SHOW_META_DESCRIPTION_MAX);
    expect(d.endsWith('…')).toBe(true);
  });

  it('marks an unknown code noindex', () => {
    const m = showMeta({ code: 'zzz', notFound: true });
    expect(m.noindex).toBe(true);
    expect(m.title).toBe('Show not found · AskStage.tv');
    // #14 review: no canonical link for a code that answers no show.
    expect(m.canonical).toBe(false);
  });

  it('defaults match index.html, so leaving the show page restores them', async () => {
    const { readFileSync } = await import('node:fs');
    const { join } = await import('node:path');
    const { SITE_META_DEFAULTS } = await import('./show-meta');
    const html = readFileSync(
      join(__dirname, '../../../../../../../apps/askstage-app/src/index.html'),
      'utf8',
    ).replace(/\s+/g, ' ');
    expect(html).toContain(`content="${SITE_META_DEFAULTS.description}"`);
    expect(html).toContain(
      `property="og:title" content="${SITE_META_DEFAULTS.title}"`,
    );
  });
});
