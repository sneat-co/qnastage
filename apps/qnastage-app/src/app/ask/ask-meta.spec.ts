import type { Meta, Title } from '@angular/platform-browser';
import { afterEach, describe, expect, it } from 'vitest';
import {
  applyAskMeta,
  ASK_META_DEFAULTS,
  askMeta,
  resetAskMeta,
} from './ask-meta';

describe('askMeta', () => {
  it('names the page by its @handle, with a canonical URL without a slash', () => {
    const m = askMeta('alex');
    expect(m).toEqual({
      title: 'Ask @alex — live Q&A on AskStage.TV',
      description:
        'Ask @alex a question on AskStage.TV. Questions are reviewed first, and approved ones are published on the page.',
      url: 'https://askstage.tv/ask/alex',
      image: 'https://askstage.tv/assets/og.jpg',
    });
    expect(m.title.length).toBeLessThanOrEqual(60);
    expect(m.description).not.toMatch(/upvote/i);
  });

  it('encodes a Unicode handle in the URL and clips a long one', () => {
    expect(askMeta('café-studio').url).toBe(
      'https://askstage.tv/ask/caf%C3%A9-studio',
    );
    expect(
      Array.from(askMeta('a'.repeat(200)).title).length,
    ).toBeLessThanOrEqual(70);
  });
});

describe('applyAskMeta / resetAskMeta', () => {
  // The two services' calls applyAskMeta and resetAskMeta make, on the jsdom document: no Angular
  // platform is needed to see what ends up in <head>.
  const head = () => ({
    title: {
      setTitle: (t: string) => {
        document.title = t;
      },
    } as unknown as Title,
    meta: {
      updateTag: (tag: Record<string, string>, selector: string) => {
        const el =
          document.head.querySelector('meta[' + selector + ']') ??
          document.head.appendChild(document.createElement('meta'));
        for (const [k, v] of Object.entries(tag)) el.setAttribute(k, v);
      },
      removeTag: (selector: string) =>
        document.head.querySelector('meta[' + selector + ']')?.remove(),
    } as unknown as Meta,
    document,
  });
  const content = (selector: string) =>
    document.head.querySelector(selector)?.getAttribute('content');

  afterEach(() => {
    document.head.innerHTML = '';
    document.title = '';
  });

  it('sets the title, description, social tags and canonical, and restores the defaults', () => {
    const h = head();

    applyAskMeta(h, askMeta('alex'));
    expect(document.title).toBe('Ask @alex — live Q&A on AskStage.TV');
    expect(content('meta[name="description"]')).toMatch(
      /^Ask @alex a question/,
    );
    expect(content('meta[property="og:title"]')).toBe(document.title);
    expect(content('meta[property="og:url"]')).toBe(
      'https://askstage.tv/ask/alex',
    );
    expect(content('meta[property="og:image"]')).toBe(
      'https://askstage.tv/assets/og.jpg',
    );
    expect(content('meta[name="twitter:title"]')).toBe(document.title);
    expect(content('meta[name="twitter:description"]')).toMatch(/^Ask @alex/);
    expect(
      document.head
        .querySelector('link[rel="canonical"]')
        ?.getAttribute('href'),
    ).toBe('https://askstage.tv/ask/alex');

    // Another handle replaces, never duplicates.
    applyAskMeta(h, askMeta('sam'));
    expect(document.head.querySelectorAll('link[rel="canonical"]').length).toBe(
      1,
    );
    expect(
      document.head.querySelectorAll('meta[name="twitter:title"]').length,
    ).toBe(1);

    // The edge's JSON-LD for this page goes on leave too.
    const ld = document.createElement('script');
    ld.type = 'application/ld+json';
    ld.textContent = JSON.stringify({ url: 'https://askstage.tv/ask/sam' });
    document.head.appendChild(ld);

    resetAskMeta(h);
    expect(document.title).toBe(ASK_META_DEFAULTS.title);
    expect(content('meta[name="description"]')).toBe(
      ASK_META_DEFAULTS.description,
    );
    expect(document.head.querySelector('link[rel="canonical"]')).toBeNull();
    expect(document.head.querySelector('meta[property="og:url"]')).toBeNull();
    expect(
      document.head.querySelector('meta[name="twitter:title"]'),
    ).toBeNull();
    expect(
      document.head.querySelector('script[type="application/ld+json"]'),
    ).toBeNull();
  });

  it("drops another handle's edge JSON-LD and keeps this page's", () => {
    for (const url of [
      'https://askstage.tv/ask/alex',
      'https://askstage.tv/ask/sam',
    ]) {
      const ld = document.createElement('script');
      ld.type = 'application/ld+json';
      ld.textContent = JSON.stringify({ '@type': 'ProfilePage', url });
      document.head.appendChild(ld);
    }

    applyAskMeta(head(), askMeta('sam'));
    const left = [
      ...document.head.querySelectorAll('script[type="application/ld+json"]'),
    ].map((s) => s.textContent);
    expect(left).toEqual([
      JSON.stringify({
        '@type': 'ProfilePage',
        url: 'https://askstage.tv/ask/sam',
      }),
    ]);
  });

  it('never adds a canonical on a preview host (*.workers.dev), and removes the edge one', () => {
    const edge = document.createElement('link');
    edge.rel = 'canonical';
    document.head.appendChild(edge);
    const preview = {
      head: document.head,
      createElement: document.createElement.bind(document),
      location: { hostname: 'qnastage-tv.account.workers.dev' },
    } as unknown as Document;

    applyAskMeta({ ...head(), document: preview }, askMeta('alex'));
    expect(document.title).toBe('Ask @alex — live Q&A on AskStage.TV');
    expect(document.head.querySelector('link[rel="canonical"]')).toBeNull();
  });
});
