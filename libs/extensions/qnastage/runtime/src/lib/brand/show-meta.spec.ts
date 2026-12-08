// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  QUESTION_META_TITLE_MAX,
  questionMeta,
  SHOW_META_DESCRIPTION_MAX,
  showMeta,
} from './show-meta';

describe('showMeta', () => {
  it('uses the show title and the agenda for a scheduled show', () => {
    const m = showMeta({
      handle: 'alex',
      slug: '2026-12-20',
      title: 'Cooking on a budget',
      description: 'A live hour\n\non cooking well for less.',
      state: 'scheduled',
      visibility: 'public',
      notFound: false,
    });
    expect(m).toEqual({
      title: 'Cooking on a budget · AskStage.TV',
      description: 'A live hour on cooking well for less.',
      url: 'https://askstage.tv/ask/alex/2026-12-20',
      noindex: false,
      canonical: true,
    });
  });

  it('falls back to a generic line without an agenda or title', () => {
    const m = showMeta({
      handle: 'alex',
      slug: '2026-12-20',
      state: 'scheduled',
      notFound: false,
    });
    expect(m.title).toBe('Live AMA video show · AskStage.TV');
    expect(m.description).toContain('“Live AMA video show”');
  });

  it('keeps a planning preview out of search engines', () => {
    expect(
      showMeta({
        handle: 'alex',
        slug: '2026-12-20',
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
          handle: 'alex',
          slug: '2026-12-20',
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
      showMeta({
        handle: 'alex',
        slug: '2026-12-20',
        title: 'T',
        state: 'cancelled',
        notFound: false,
      }).description,
    ).toMatch(/^Cancelled\. /);
    expect(
      showMeta({
        handle: 'alex',
        slug: '2026-12-20',
        title: 'T',
        state: 'live',
        notFound: false,
      }).description,
    ).toMatch(/^Live now\. /);
  });

  it('clips a long agenda to the description limit', () => {
    const d = showMeta({
      handle: 'alex',
      slug: '2026-12-20',
      title: 'T',
      description: 'x'.repeat(400),
      notFound: false,
    }).description;
    expect(Array.from(d)).toHaveLength(SHOW_META_DESCRIPTION_MAX);
    expect(d.endsWith('…')).toBe(true);
  });

  it('marks an unknown show noindex', () => {
    const m = showMeta({ handle: 'alex', slug: 'missing', notFound: true });
    expect(m.noindex).toBe(true);
    expect(m.title).toBe('Show not found · AskStage.TV');
    // #14 review: no canonical link for a slug that answers no show.
    expect(m.canonical).toBe(false);
  });

  it('defaults match index.html, so leaving the show page restores them', async () => {
    const { readFileSync } = await import('node:fs');
    const { join } = await import('node:path');
    const { SITE_META_DEFAULTS } = await import('./show-meta');
    const html = readFileSync(
      join(__dirname, '../../../../../../../apps/qnastage-app/src/index.html'),
      'utf8',
    ).replace(/\s+/g, ' ');
    expect(html).toContain(`content="${SITE_META_DEFAULTS.description}"`);
    expect(html).toContain(
      `property="og:title" content="${SITE_META_DEFAULTS.title}"`,
    );
  });
});

describe('questionMeta', () => {
  const found = {
    showTitle: 'Cooking on a budget',
    text: 'How do you plan a week of dinners for under €40?',
    number: 3,
    path: '/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY/how-do-you-plan',
    hasClip: true,
  };

  it('a found question is indexable, canonical to the server path whatever the visited slug', () => {
    const m = questionMeta({
      handle: 'alex',
      slug: '2026-12-20',
      questionID: 'q_AbCdEf0123456789xY',
      found,
    });
    expect(m).toEqual({
      title: 'How do you plan a week of dinners for under €40? · AskStage.TV',
      description:
        'Question 3 from “Cooking on a budget” on AskStage.TV: watch the answer. How do you plan a week of dinners for under €40?',
      url: 'https://askstage.tv/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY/how-do-you-plan',
      noindex: false,
      canonical: true,
    });
  });

  it('clips a long question in the title and the description', () => {
    const text = 'Why '.repeat(80);
    const m = questionMeta({
      handle: 'alex',
      slug: '2026-12-20',
      questionID: 'q_AbCdEf0123456789xY',
      found: { ...found, text, hasClip: false },
    });
    expect(Array.from(m.title.replace(' · AskStage.TV', '')).length).toBe(
      QUESTION_META_TITLE_MAX,
    );
    expect(Array.from(m.description).length).toBe(SHOW_META_DESCRIPTION_MAX);
    expect(m.description).not.toContain('watch the answer');
  });

  it('anything not found is noindex with no canonical link', () => {
    const m = questionMeta({
      handle: 'alex',
      slug: '2026-12-20',
      questionID: 'q_AbCdEf0123456789xY',
    });
    expect(m.noindex).toBe(true);
    expect(m.canonical).toBe(false);
    expect(m.title).toBe('Question not found · AskStage.TV');
  });
});
