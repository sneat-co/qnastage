import assert from 'node:assert/strict';
import test from 'node:test';
import dispatcher from './dispatch.mjs';
import {
  askHandle,
  askMeta,
  escapeHtml,
  pageMeta,
  publicReadPath,
  readAsk,
  readPublic,
  rewriteHead,
  MISS_TTL_S,
} from './head.mjs';

// FakeRewriter applies HTMLRewriter's element API to the fixture document
// with string operations: enough for the selectors head.mjs uses.
class FakeRewriter {
  handlers = [];
  on(selector, handler) {
    this.handlers.push([selector, handler]);
    return this;
  }
  // Async where the real one streams: the dispatcher returns it from an
  // async fetch, so a promise of the response is the same to callers.
  async transform(response) {
    const handlers = this.handlers;
    let html = await response.text();
    {
      {
        for (const [selector, { element }] of handlers) {
          const tag = selector.split('[')[0];
          const attr = /\[([a-z]+)="([^"]+)"\]/.exec(selector);
          const pattern = attr
            ? new RegExp(`<${tag}\\s[^>]*${attr[1]}="${attr[2]}"[^>]*>`)
            : new RegExp(`<${tag}(?:\\s[^>]*)?>([\\s\\S]*?)</${tag}>`);
          html = html.replace(pattern, (whole) => {
            let out = whole;
            element({
              setAttribute: (name, value) => {
                out = out.replace(
                  new RegExp(`${name}="[^"]*"`),
                  `${name}="${escapeHtml(value)}"`,
                );
              },
              setInnerContent: (text) => {
                out = `<${tag}>${escapeHtml(text)}</${tag}>`;
              },
              append: (h) => {
                out = out.replace(new RegExp(`</${tag}>$`), h + `</${tag}>`);
              },
              prepend: (h) => {
                out = out.replace(/^<[^>]+>/, (open) => open + h);
              },
            });
            return out;
          });
        }
      }
    }
    return new Response(html, response);
  }
}

const doc =
  '<!doctype html><html><head><title>AskStage.TV</title><meta name="description" content="default" />' +
  '<meta property="og:title" content="AskStage.TV" /><meta property="og:description" content="default" /></head>' +
  '<body><qnastage-root></qnastage-root></body></html>';

const publicShow = {
  code: 'k7f2xm',
  slug: '2026-12-20',
  askHandle: 'alex',
  title: 'Friday Q&A',
  description: 'Ask me <anything>.',
  state: 'live',
  visibility: 'public',
  handle: '@TheCreator',
};
const question = {
  id: 'q_AbCdEf0123456789xY',
  text: 'How do you price a sponsorship?',
  number: 7,
  presentedAt: '2026-11-21T17:02:08Z',
  path: '/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY/how-do-you-price-a-sponsorship',
  clip: { platform: 'youtube', videoID: 'dQw4w9WgXcQ', start: 124, end: 186 },
};

test('publicReadPath maps only ask show and question pages, keeping the ID case', () => {
  assert.equal(
    publicReadPath('/ask/alex/2026-12-20'),
    '/v0/qnastage/ask/alex/2026-12-20',
  );
  assert.equal(
    publicReadPath('/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY'),
    '/v0/qnastage/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY',
  );
  assert.equal(
    publicReadPath('/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY/any-slug'),
    '/v0/qnastage/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY',
  );
  // Handle and slug fold case; the question ID never.
  assert.equal(
    publicReadPath('/ask/ALEX/2026-12-20/q/q_AbCdEf0123456789xY/Some_Stale-Slug'),
    '/v0/qnastage/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY',
  );
  assert.equal(
    publicReadPath('/ask/ALEX/Home-Studios'),
    '/v0/qnastage/ask/alex/home-studios',
  );
  for (const p of [
    '/ask/alex/live',
    '/ask/alex/next',
    '/ask/alex/live/q/q_AbCdEf0123456789xY',
    '/show/k7f2xm',
    '/show/k7f2xm/edit',
    '/studio/p/alex/k7f2xm',
    '/ask/alex/2026-12-20/q/q_short',
    '/youtube/@x',
  ]) {
    assert.equal(publicReadPath(p), undefined, p);
  }
});

test('pageMeta: show pages are indexable only when public', () => {
  const m = pageMeta({ show: publicShow });
  assert.equal(m.title, 'Friday Q&A · AskStage.TV');
  assert.equal(m.description, 'Live now. Ask me <anything>.');
  assert.equal(m.url, 'https://askstage.tv/ask/alex/2026-12-20');
  assert.equal(m.indexable, true);
  assert.equal(
    pageMeta({ show: { ...publicShow, visibility: 'unlisted' } }).indexable,
    false,
  );
  assert.equal(
    pageMeta({ show: { ...publicShow, state: 'planning' } }).indexable,
    false,
  );
  const cancelled = pageMeta({
    show: {
      code: 'k7f2xm',
      title: '',
      state: 'cancelled',
      visibility: 'public',
    },
  });
  assert.equal(cancelled.title, 'Live AMA video show · AskStage.TV');
  assert.match(
    cancelled.description,
    /^Cancelled\. Ask and upvote questions for “Live AMA video show”/,
  );
  assert.equal(
    pageMeta({ show: { ...publicShow, state: 'ended' } }).description,
    'Ask me <anything>.',
  );
  assert.equal(pageMeta({}), undefined);
  assert.equal(pageMeta(undefined), undefined);
  assert.equal(pageMeta({ show: { title: 'x' } }), undefined);
});

test('pageMeta: question pages carry the question, never the asker, and JSON-LD for a clip', () => {
  const m = pageMeta({ show: publicShow, question });
  assert.equal(m.title, 'Q7: How do you price a sponsorship? · AskStage.TV');
  assert.equal(
    m.description,
    'How do you price a sponsorship? Asked on “Friday Q&A”, a live AMA on AskStage.TV.',
  );
  assert.equal(m.url, 'https://askstage.tv' + question.path);
  assert.equal(m.indexable, true);
  assert.match(m.noscript, /<h1>How do you price a sponsorship\?<\/h1>/);
  assert.match(
    m.noscript,
    /href="https:\/\/askstage.tv\/ask\/alex\/2026-12-20">Friday Q&amp;A<\/a>\.<\/p>/,
  );
  const ld = JSON.parse(m.jsonLD);
  assert.equal(ld['@type'], 'VideoObject');
  assert.equal(
    ld.embedUrl,
    'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?start=124&end=186',
  );
  const bare = pageMeta({
    show: { ...publicShow, handle: undefined },
    question: {
      ...question,
      number: 0,
      clip: undefined,
      text: '<script>x</script>',
    },
  });
  assert.equal(bare.jsonLD, undefined);
  assert.equal(bare.title, '<script>x</script> · AskStage.TV');
  assert.ok(!bare.noscript.toLowerCase().includes('<script'));
  // A public page never credits a channel, even when the answer carries one.
  assert.doesNotMatch(
    pageMeta({ show: publicShow, question }).description,
    /TheCreator/,
  );
  const open = pageMeta({
    show: publicShow,
    question: {
      ...question,
      text: '</script><b>',
      clip: { platform: 'youtube', videoID: 'dQw4w9WgXcQ', start: 3 },
    },
  });
  for (const clip of [
    { platform: 'twitch', videoID: 'dQw4w9WgXcQ', start: 3 },
    { platform: 'youtube', videoID: 'x"><script>', start: 3 },
    { platform: 'youtube', start: 3 },
  ]) {
    assert.equal(
      pageMeta({ show: publicShow, question: { ...question, clip } }).jsonLD,
      undefined,
      JSON.stringify(clip),
    );
  }
  assert.equal(
    JSON.parse(open.jsonLD).embedUrl,
    'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?start=3',
  );
  assert.doesNotMatch(open.jsonLD, /<\/script>/);
  assert.equal(
    pageMeta({
      show: { ...publicShow, title: 'x'.repeat(200) },
      question: { ...question, text: 'y'.repeat(400) },
    }).title.length,
    70 + ' · AskStage.TV'.length,
  );
});

test('readPublic: a 404 is kept 30 s in this zone; nothing else is (batch review m3)', async () => {
  const kept = new Map();
  const cache = {
    match: async (key) => kept.get(key.url),
    put: async (key, response) => {
      assert.equal(
        response.headers.get('Cache-Control'),
        `max-age=${MISS_TTL_S}`,
      );
      kept.set(key.url, response);
    },
  };
  let reads = 0;
  const missing = async () => (reads++, new Response('{}', { status: 404 }));
  assert.equal(
    await readPublic('https://api.example', '/ask/alex/2026-12-20', missing, cache),
    undefined,
  );
  assert.equal(
    await readPublic('https://api.example', '/ask/alex/2026-12-20', missing, cache),
    undefined,
  );
  assert.equal(reads, 1, 'the second load reads nothing');
  assert.deepEqual(
    [...kept.keys()],
    [
      'https://askstage.tv/__edge/public-page-miss/v0/qnastage/ask/alex/2026-12-20',
    ],
  );
  // Another page reads; an answer, a 5xx and a failure are never kept.
  const ok = async () => (reads++, Response.json({ show: publicShow }));
  assert.equal(
    (await readPublic('https://api.example', '/ask/alex/2026-12-21', ok, cache))
      .indexable,
    true,
  );
  assert.equal(
    (await readPublic('https://api.example', '/ask/alex/2026-12-21', ok, cache))
      .indexable,
    true,
  );
  const down = async () => (reads++, new Response('', { status: 503 }));
  await readPublic('https://api.example', '/ask/alex/2026-12-22', down, cache);
  await readPublic('https://api.example', '/ask/alex/2026-12-22', down, cache);
  assert.equal(reads, 5);
  assert.equal(kept.size, 1);
  // A failing cache is no cache: the page is read.
  const broken = {
    match: async () => {
      throw new Error('x');
    },
    put: async () => {
      throw new Error('x');
    },
  };
  assert.equal(
    (await readPublic('https://api.example', '/ask/alex/2026-12-21', ok, broken))
      .indexable,
    true,
  );
});

test('readPublic: one read, any failure leaves the page alone', async () => {
  const asked = [];
  const ok = async (url, init) => {
    asked.push([url, init.headers.Accept, init.cf.cacheTtlByStatus]);
    return Response.json({ show: publicShow });
  };
  assert.equal(
    (await readPublic('https://api.example/', '/ask/alex/2026-12-20', ok)).indexable,
    true,
  );
  assert.deepEqual(asked, [
    [
      'https://api.example/v0/qnastage/ask/alex/2026-12-20',
      'application/json',
      { '200-299': 60, '300-599': 0 },
    ],
  ]);
  assert.equal(
    await readPublic(undefined, '/ask/alex/2026-12-20', ok),
    undefined,
  );
  assert.equal(
    await readPublic('https://api.example', '/shows', ok),
    undefined,
  );
  assert.equal(
    await readPublic(
      'https://api.example',
      '/ask/alex/2026-12-20',
      async () => new Response('{}', { status: 404 }),
    ),
    undefined,
  );
  assert.equal(
    await readPublic('https://api.example', '/ask/alex/2026-12-20', async () => {
      throw new Error('down');
    }),
    undefined,
  );
  assert.equal(
    await readPublic(
      'https://api.example',
      '/ask/alex/2026-12-20',
      async () => new Response('not json'),
    ),
    undefined,
  );
});

test('rewriteHead sets title, description, og tags, canonical and the noscript block', async () => {
  const indexable = pageMeta({ show: publicShow, question });
  let html = await (
    await rewriteHead(new Response(doc), indexable, FakeRewriter)
  ).text();
  assert.match(
    html,
    /<title>Q7: How do you price a sponsorship\? · AskStage.TV<\/title>/,
  );
  assert.match(html, /<meta name="description" content="How do you price/);
  assert.match(html, /<meta property="og:title" content="Q7: How do you price/);
  assert.match(
    html,
    /<link rel="canonical" href="https:\/\/askstage.tv\/ask\/alex\/2026-12-20\/q\/q_AbCdEf0123456789xY\/how-do-you-price-a-sponsorship" \/>/,
  );
  assert.match(html, /<script type="application\/ld\+json">/);
  assert.match(html, /<body><noscript><main><h1>/);
  assert.doesNotMatch(html, /name="robots"/);
  html = await (
    await rewriteHead(
      new Response(doc),
      pageMeta({ show: { ...publicShow, visibility: 'unlisted' } }),
      FakeRewriter,
    )
  ).text();
  assert.match(html, /<meta name="robots" content="noindex" \/>/);
  assert.doesNotMatch(html, /rel="canonical"|<noscript>|ld\+json/);
  assert.match(
    html,
    /<meta property="og:url" content="https:\/\/askstage.tv\/ask\/alex\/2026-12-20" \/>/,
  );
});

test('dispatch: a public show page is indexable with its head; unlisted, failed and other show pages stay noindex', async (t) => {
  const realFetch = globalThis.fetch;
  const realRewriter = globalThis.HTMLRewriter;
  t.after(() => {
    globalThis.fetch = realFetch;
    globalThis.HTMLRewriter = realRewriter;
  });
  globalThis.HTMLRewriter = FakeRewriter;
  let answer = { show: publicShow };
  let reads = 0;
  globalThis.fetch = async (url) => {
    reads++;
    if (url.includes('/q/q_bbbbbbbbbbbbbbbbbb'))
      return new Response('{}', { status: 404 });
    return Response.json(
      url.includes('/q/') ? { show: publicShow, question } : answer,
    );
  };
  const env = {
    QNASTAGE_API_ORIGIN: 'https://api.example',
    QNASTAGE_APP: {
      fetch: () =>
        new Response(doc, {
          headers: {
            'Content-Type': 'text/html; charset=utf-8',
            ETag: '"app"',
            'Content-Length': String(doc.length),
          },
        }),
    },
  };
  const get = (path, method = 'GET') =>
    dispatcher.fetch(
      new Request('https://askstage.tv' + path, {
        method,
        headers: { Accept: 'text/html' },
      }),
      env,
    );

  let r = await get('/ask/alex/2026-12-20');
  assert.equal(r.headers.get('X-Robots-Tag'), null);
  assert.equal(r.headers.get('ETag'), null);
  assert.equal(r.headers.get('Content-Length'), null);
  assert.match(
    await r.text(),
    /<title>Friday Q&amp;A · AskStage.TV<\/title>.*rel="canonical"/s,
  );

  r = await get('/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY/stale-slug');
  assert.equal(r.status, 200);
  assert.equal(r.headers.get('X-Robots-Tag'), null);
  assert.match(
    await r.text(),
    /rel="canonical" href="https:\/\/askstage.tv\/ask\/alex\/2026-12-20\/q\/q_AbCdEf0123456789xY\/how-do-you-price-a-sponsorship"/,
  );

  r = await get('/ask/alex/2026-12-20/q/q_bbbbbbbbbbbbbbbbbb');
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');
  assert.equal(await r.text(), doc);

  answer = { show: { ...publicShow, visibility: 'unlisted' } };
  r = await get('/ask/alex/2026-12-20');
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');
  assert.match(
    await r.text(),
    /<title>Friday Q&amp;A · AskStage.TV<\/title>.*name="robots" content="noindex"/s,
  );

  const before = reads;
  // Studio's pages and dynamic CTA shortcuts (/live, /next) never read the public page at the edge.
  for (const page of [
    '/studio/p/alex',
    '/studio/p/alex/k7f2xm',
    '/studio/p/alex/k7f2xm/edit',
    '/ask/alex/live',
    '/ask/alex/next',
  ]) {
    r = await get(page);
    assert.equal(r.headers.get('X-Robots-Tag'), 'noindex', page);
    assert.equal(await r.text(), doc, page);
  }
  assert.equal(reads, before, 'Studio and dynamic CTA pages read nothing');

  // HEAD of a public page reads too and gets the same robots header, unrewritten.
  answer = { show: publicShow };
  env.QNASTAGE_APP.fetch = () =>
    new Response(null, { headers: { 'Content-Type': 'text/html' } });
  r = await get('/ask/alex/2026-12-20', 'HEAD');
  assert.equal(r.headers.get('X-Robots-Tag'), null);
  assert.equal(await r.text(), '');

  // A per-show document is never revalidated against index.html's validator.
  let forwarded;
  env.QNASTAGE_APP.fetch = (req) => {
    forwarded = req;
    return new Response(doc, { headers: { 'Content-Type': 'text/html' } });
  };
  r = await dispatcher.fetch(
    new Request('https://askstage.tv/ask/alex/2026-12-20', {
      headers: {
        Accept: 'text/html',
        'If-None-Match': '"app"',
        'If-Modified-Since': 'Thu, 19 Nov 2026 00:00:00 GMT',
      },
    }),
    env,
  );
  assert.equal(r.status, 200);
  assert.equal(forwarded.headers.get('If-None-Match'), null);
  assert.equal(forwarded.headers.get('If-Modified-Since'), null);
  assert.equal(r.headers.get('X-Robots-Tag'), null);

  // A 304 for some other reason is passed on, noindex, never rewritten.
  env.QNASTAGE_APP.fetch = () =>
    new Response(null, { status: 304, headers: { ETag: '"app"' } });
  r = await get('/ask/alex/2026-12-20');
  assert.equal(r.status, 304);
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');

  // The channel link and profile are app documents, noindex in the MVP, never read.
  env.QNASTAGE_APP.fetch = () =>
    new Response(doc, { headers: { 'Content-Type': 'text/html' } });
  const n = reads;
  for (const page of ['/youtube/@TheCreator', '/youtube/@TheCreator/profile']) {
    r = await get(page);
    assert.equal(r.status, 200, page);
    assert.equal(r.headers.get('X-Robots-Tag'), 'noindex', page);
  }
  assert.equal(reads, n);

  // A preview host: noindex and no canonical link, though the show is public.
  r = await dispatcher.fetch(
    new Request('https://qnastage-tv.account.workers.dev/ask/alex/2026-12-20', {
      headers: { Accept: 'text/html' },
    }),
    env,
  );
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');
  const preview = await r.text();
  assert.doesNotMatch(preview, /rel="canonical"/);
  assert.match(preview, /name="robots" content="noindex"/);
});

const askDoc =
  '<!doctype html><html><head><title>AskStage.TV</title><meta name="description" content="default" />' +
  '<meta property="og:title" content="AskStage.TV" /><meta property="og:description" content="default" />' +
  '<meta property="og:image" content="https://askstage.tv/assets/og.jpg" /></head>' +
  '<body><qnastage-root></qnastage-root></body></html>';

test('askHandle reads one handle segment, percent-decoded', () => {
  assert.equal(askHandle('/ask/alex'), 'alex');
  assert.equal(askHandle('/ask/caf%C3%A9-studio'), 'café-studio');
  for (const path of [
    '/ask',
    '/ask/',
    '/ask/alex/',
    '/ask/alex/more',
    '/ask/a--b',
    '/ask/%ZZ',
    '/ask/a%2Fb',
    '/show/k7f2xm',
  ])
    assert.equal(askHandle(path), undefined, path);
});

test('askMeta names the handle only: title, description, canonical, social tags and JSON-LD', () => {
  const m = askMeta('alex');
  assert.equal(m.title, 'Ask @alex — live Q&A on AskStage.TV');
  assert.ok(Array.from(m.title).length <= 60);
  assert.match(m.description, /^Ask @alex a question on AskStage\.TV\./);
  assert.ok(Array.from(m.description).length <= 160);
  assert.doesNotMatch(m.description, /upvote/i);
  assert.equal(m.url, 'https://askstage.tv/ask/alex');
  assert.equal(m.image, 'https://askstage.tv/assets/og.jpg');
  assert.equal(m.indexable, true);
  const [profile, crumbs] = JSON.parse(m.jsonLD);
  assert.deepEqual(profile, {
    '@context': 'https://schema.org',
    '@type': 'ProfilePage',
    url: 'https://askstage.tv/ask/alex',
    mainEntity: {
      '@type': 'Person',
      name: '@alex',
      url: 'https://askstage.tv/ask/alex',
    },
  });
  assert.equal(crumbs['@type'], 'BreadcrumbList');
  assert.deepEqual(
    crumbs.itemListElement.map((i) => [i.position, i.name, i.item]),
    [
      [1, 'AskStage.TV', 'https://askstage.tv/'],
      [2, 'Ask @alex', 'https://askstage.tv/ask/alex'],
    ],
  );
  // A Unicode handle keeps its percent-encoded canonical URL; a long one is clipped.
  assert.equal(
    askMeta('café-studio').url,
    'https://askstage.tv/ask/caf%C3%A9-studio',
  );
  assert.ok(Array.from(askMeta('a'.repeat(200)).title).length <= 70);
});

test('rewriteHead renders an Ask page: title, description, canonical, og, twitter and JSON-LD', async () => {
  const html = await (
    await rewriteHead(new Response(askDoc), askMeta('alex'), FakeRewriter)
  ).text();
  assert.match(html, /<title>Ask @alex — live Q&amp;A on AskStage.TV<\/title>/);
  assert.match(html, /<meta name="description" content="Ask @alex a question/);
  assert.match(html, /<meta property="og:title" content="Ask @alex — live/);
  assert.match(html, /<meta property="og:description" content="Ask @alex a/);
  assert.match(
    html,
    /<meta property="og:image" content="https:\/\/askstage.tv\/assets\/og.jpg"/,
  );
  assert.match(
    html,
    /<meta property="og:url" content="https:\/\/askstage.tv\/ask\/alex" \/>/,
  );
  assert.match(
    html,
    /<link rel="canonical" href="https:\/\/askstage.tv\/ask\/alex" \/>/,
  );
  assert.match(html, /<meta name="twitter:title" content="Ask @alex — live/);
  assert.match(html, /<meta name="twitter:description" content="Ask @alex a/);
  assert.match(html, /<script type="application\/ld\+json">\[\{"@context"/);
  assert.equal(html.match(/rel="canonical"/g).length, 1);
  assert.doesNotMatch(html, /name="robots"/);
});

test('readAsk: a claimed handle is read once; 404 is missing and kept 30 s; any other failure leaves the page alone', async () => {
  const asked = [];
  const ok = async (url, init) => {
    asked.push([url, init.headers.Accept]);
    return Response.json({ handle: 'alex', questions: [] });
  };
  const read = await readAsk('https://api.example/', '/ask/alex', ok, null);
  assert.equal(read.meta.url, 'https://askstage.tv/ask/alex');
  assert.deepEqual(asked, [
    ['https://api.example/v0/qnastage/ask/alex', 'application/json'],
  ]);
  // The handle is percent-encoded for the API, decoded from the page's path.
  const unicode = async (url) =>
    Response.json({ handle: 'café-studio', questions: [], echo: url });
  const cafe = await readAsk(
    'https://api.example',
    '/ask/caf%C3%A9-studio',
    unicode,
    null,
  );
  assert.equal(cafe.meta.url, 'https://askstage.tv/ask/caf%C3%A9-studio');

  const kept = new Map();
  const cache = {
    match: async (key) => kept.get(key.url),
    put: async (key, response) => {
      assert.equal(
        response.headers.get('Cache-Control'),
        `max-age=${MISS_TTL_S}`,
      );
      kept.set(key.url, response);
    },
  };
  let reads = 0;
  const missing = async () => (
    reads++,
    new Response('{"error":{"code":"ask_page_not_found"}}', { status: 404 })
  );
  for (let i = 0; i < 2; i++)
    assert.deepEqual(
      await readAsk('https://api.example', '/ask/nobody', missing, cache),
      { missing: true },
    );
  assert.equal(reads, 1, 'the second load reads nothing');
  assert.deepEqual(
    [...kept.keys()],
    ['https://askstage.tv/__edge/public-page-miss/v0/qnastage/ask/nobody'],
  );

  const bad = [
    async () => new Response('', { status: 503 }),
    // A 404 that is not the API's own answer (an unregistered route).
    async () => new Response('404 page not found', { status: 404 }),
    async () =>
      new Response('{"error":{"code":"not_found"}}', { status: 404 }),
    async () => new Response('not json', { status: 200 }),
    async () => Response.json({ handle: 'Not A Handle' }),
    async () => Response.json({}),
    async () => {
      throw new Error('down');
    },
  ];
  for (const fetchImpl of bad)
    assert.equal(
      await readAsk('https://api.example', '/ask/alex', fetchImpl, null),
      undefined,
    );
  // No API origin, or a path that is no Ask page: nothing is read.
  assert.equal(await readAsk('', '/ask/alex', ok, null), undefined);
  assert.equal(
    await readAsk('https://api.example', '/show/k7f2xm', ok, null),
    undefined,
  );
  assert.equal(asked.length, 1);
});

test('dispatch: Ask pages are indexable with their own head when claimed, a real 404 when not, and noindex when unknown', async (t) => {
  const realFetch = globalThis.fetch;
  const realRewriter = globalThis.HTMLRewriter;
  t.after(() => {
    globalThis.fetch = realFetch;
    globalThis.HTMLRewriter = realRewriter;
  });
  globalThis.HTMLRewriter = FakeRewriter;
  let reads = [];
  let api = (handle) =>
    handle === 'alex'
      ? Response.json({ handle: 'alex', questions: [] })
      : new Response('{"error":{"code":"ask_page_not_found"}}', {
          status: 404,
        });
  globalThis.fetch = async (url) => {
    reads.push(url);
    return api(decodeURIComponent(url.split('/').pop()));
  };
  const env = {
    QNASTAGE_API_ORIGIN: 'https://api.example',
    MARKETING_ASSETS: { fetch: () => new Response(null, { status: 404 }) },
    QNASTAGE_APP: {
      fetch: () =>
        new Response(askDoc, {
          headers: {
            'Content-Type': 'text/html; charset=utf-8',
            ETag: '"app"',
            'Content-Length': String(askDoc.length),
          },
        }),
    },
  };
  const get = (path, method = 'GET', host = 'https://askstage.tv') =>
    dispatcher.fetch(
      new Request(host + path, { method, headers: { Accept: 'text/html' } }),
      env,
    );

  // A claimed handle: 200, its own head, no noindex, also behind /app.
  for (const path of ['/ask/alex', '/app/ask/alex']) {
    const r = await get(path);
    assert.equal(r.status, 200, path);
    assert.equal(r.headers.get('X-Robots-Tag'), null, path);
    assert.equal(r.headers.get('ETag'), null, path);
    assert.equal(r.headers.get('Content-Length'), null, path);
    const html = await r.text();
    assert.match(
      html,
      /<title>Ask @alex — live Q&amp;A on AskStage.TV<\/title>/,
    );
    assert.match(
      html,
      /<link rel="canonical" href="https:\/\/askstage.tv\/ask\/alex" \/>/,
    );
    assert.match(html, /"@type":"ProfilePage"/);
    assert.match(html, /"@type":"BreadcrumbList"/);
  }

  // HEAD on a claimed page advertises no validator or length of index.html.
  {
    const r = await get('/ask/alex', 'HEAD');
    assert.equal(r.status, 200);
    assert.equal(r.headers.get('ETag'), null);
    assert.equal(r.headers.get('Content-Length'), null);
  }

  // An unclaimed handle: a real 404, noindex, the app's document untouched.
  let r = await get('/ask/nonexistent-handle-xyz');
  assert.equal(r.status, 404);
  assert.equal(r.statusText, 'Not Found');
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');
  assert.equal(await r.text(), askDoc);
  r = await get('/ask/nonexistent-handle-xyz', 'HEAD');
  assert.equal(r.status, 404);
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');

  // The API failing is not a 404: the page is served as it is, noindex.
  api = () => new Response('', { status: 503 });
  r = await get('/ask/alex');
  assert.equal(r.status, 200);
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');
  assert.equal(await r.text(), askDoc);

  // /ask/{handle}/ redirects (301) to /ask/{handle}, keeping the query and
  // reading nothing; /app paths and other shapes are not redirected.
  reads = [];
  r = await get('/ask/alex/?question=q_AbCdEf0123456789xY');
  assert.equal(r.status, 301);
  assert.equal(
    r.headers.get('Location'),
    'https://askstage.tv/ask/alex?question=q_AbCdEf0123456789xY',
  );
  assert.equal(r.headers.get('X-Robots-Tag'), null);
  assert.equal(r.headers.get('X-Frame-Options'), 'SAMEORIGIN');
  r = await get('/ask/caf%C3%A9-studio/');
  assert.equal(r.status, 301);
  assert.equal(
    r.headers.get('Location'),
    'https://askstage.tv/ask/caf%C3%A9-studio',
  );
  r = await get('/ask/alex/', 'GET', 'https://qnastage-tv.account.workers.dev');
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');
  for (const path of [
    '/ask/',
    '/ask//',
    '/ask/alex/more/',
    '/ask/a--b/',
    // An encoded separator would redirect to a path the app refuses.
    '/ask%2Falex/',
    '/ask%2falex/',
  ]) {
    r = await get(path);
    assert.notEqual(r.status, 301, path);
  }
  assert.deepEqual(reads, []);

  // A preview host: noindex and no canonical link, though the handle is claimed.
  api = (handle) => Response.json({ handle, questions: [] });
  r = await get('/ask/alex', 'GET', 'https://qnastage-tv.account.workers.dev');
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');
  const preview = await r.text();
  assert.doesNotMatch(preview, /rel="canonical"/);
  assert.match(preview, /name="robots" content="noindex"/);

  // An Ask page is never revalidated against index.html's validator.
  let forwarded;
  env.QNASTAGE_APP.fetch = (req) => {
    forwarded = req;
    return new Response(askDoc, { headers: { 'Content-Type': 'text/html' } });
  };
  r = await dispatcher.fetch(
    new Request('https://askstage.tv/ask/alex', {
      headers: { Accept: 'text/html', 'If-None-Match': '"app"' },
    }),
    env,
  );
  assert.equal(r.status, 200);
  assert.equal(forwarded.headers.get('If-None-Match'), null);
});
