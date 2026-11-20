import assert from 'node:assert/strict';
import test from 'node:test';
import dispatcher from './dispatch.mjs';
import {
  escapeHtml,
  pageMeta,
  publicReadPath,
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
  '<!doctype html><html><head><title>AskStage.tv</title><meta name="description" content="default" />' +
  '<meta property="og:title" content="AskStage.tv" /><meta property="og:description" content="default" /></head>' +
  '<body><askstage-root></askstage-root></body></html>';

const publicShow = {
  code: 'k7f2xm',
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
  path: '/show/k7f2xm/q/q_AbCdEf0123456789xY/how-do-you-price-a-sponsorship',
  clip: { platform: 'youtube', videoID: 'dQw4w9WgXcQ', start: 124, end: 186 },
};

test('publicReadPath maps only show and question pages, keeping the ID case', () => {
  assert.equal(
    publicReadPath('/show/k7f2xm'),
    '/v0/askstage/public_page/k7f2xm',
  );
  assert.equal(
    publicReadPath('/show/k7f2xm/q/q_AbCdEf0123456789xY'),
    '/v0/askstage/public_page/k7f2xm/q/q_AbCdEf0123456789xY',
  );
  assert.equal(
    publicReadPath('/show/k7f2xm/q/q_AbCdEf0123456789xY/any-slug'),
    '/v0/askstage/public_page/k7f2xm/q/q_AbCdEf0123456789xY',
  );
  // The code folds case (as the app's matcher does); the question ID never.
  assert.equal(
    publicReadPath('/show/K7F2XM/q/q_AbCdEf0123456789xY/Some_Stale-Slug'),
    '/v0/askstage/public_page/k7f2xm/q/q_AbCdEf0123456789xY',
  );
  assert.equal(
    publicReadPath('/show/K7F2XM'),
    '/v0/askstage/public_page/k7f2xm',
  );
  for (const p of [
    '/show/k7f2xm/edit',
    '/host/k7f2xm',
    '/show/k7f2xm/q/q_short',
    '/youtube/@x',
  ]) {
    assert.equal(publicReadPath(p), undefined, p);
  }
});

test('pageMeta: show pages are indexable only when public', () => {
  const m = pageMeta({ show: publicShow });
  assert.equal(m.title, 'Friday Q&A · AskStage.tv');
  assert.equal(m.description, 'Live now. Ask me <anything>.');
  assert.equal(m.url, 'https://askstage.tv/show/k7f2xm');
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
  assert.equal(cancelled.title, 'Live AMA video show · AskStage.tv');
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
  assert.equal(m.title, 'Q7: How do you price a sponsorship? · AskStage.tv');
  assert.equal(
    m.description,
    'How do you price a sponsorship? Asked on “Friday Q&A”, a live AMA on AskStage.tv.',
  );
  assert.equal(m.url, 'https://askstage.tv' + question.path);
  assert.equal(m.indexable, true);
  assert.match(m.noscript, /<h1>How do you price a sponsorship\?<\/h1>/);
  assert.match(
    m.noscript,
    /href="https:\/\/askstage.tv\/show\/k7f2xm">Friday Q&amp;A<\/a>\.<\/p>/,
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
  assert.equal(bare.title, '<script>x</script> · AskStage.tv');
  assert.doesNotMatch(bare.noscript, /<script>/);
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
    70 + ' · AskStage.tv'.length,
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
    await readPublic('https://api.example', '/show/k7f2xm', missing, cache),
    undefined,
  );
  assert.equal(
    await readPublic('https://api.example', '/show/k7f2xm', missing, cache),
    undefined,
  );
  assert.equal(reads, 1, 'the second load reads nothing');
  assert.deepEqual(
    [...kept.keys()],
    [
      'https://askstage.tv/__edge/public-page-miss/v0/askstage/public_page/k7f2xm',
    ],
  );
  // Another page reads; an answer, a 5xx and a failure are never kept.
  const ok = async () => (reads++, Response.json({ show: publicShow }));
  assert.equal(
    (await readPublic('https://api.example', '/show/bcdf23', ok, cache))
      .indexable,
    true,
  );
  assert.equal(
    (await readPublic('https://api.example', '/show/bcdf23', ok, cache))
      .indexable,
    true,
  );
  const down = async () => (reads++, new Response('', { status: 503 }));
  await readPublic('https://api.example', '/show/ghjk45', down, cache);
  await readPublic('https://api.example', '/show/ghjk45', down, cache);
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
    (await readPublic('https://api.example', '/show/bcdf23', ok, broken))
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
    (await readPublic('https://api.example/', '/show/k7f2xm', ok)).indexable,
    true,
  );
  assert.deepEqual(asked, [
    [
      'https://api.example/v0/askstage/public_page/k7f2xm',
      'application/json',
      { '200-299': 60, '300-599': 0 },
    ],
  ]);
  assert.equal(await readPublic(undefined, '/show/k7f2xm', ok), undefined);
  assert.equal(
    await readPublic('https://api.example', '/shows', ok),
    undefined,
  );
  assert.equal(
    await readPublic(
      'https://api.example',
      '/show/k7f2xm',
      async () => new Response('{}', { status: 404 }),
    ),
    undefined,
  );
  assert.equal(
    await readPublic('https://api.example', '/show/k7f2xm', async () => {
      throw new Error('down');
    }),
    undefined,
  );
  assert.equal(
    await readPublic(
      'https://api.example',
      '/show/k7f2xm',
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
    /<title>Q7: How do you price a sponsorship\? · AskStage.tv<\/title>/,
  );
  assert.match(html, /<meta name="description" content="How do you price/);
  assert.match(html, /<meta property="og:title" content="Q7: How do you price/);
  assert.match(
    html,
    /<link rel="canonical" href="https:\/\/askstage.tv\/show\/k7f2xm\/q\/q_AbCdEf0123456789xY\/how-do-you-price-a-sponsorship" \/>/,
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
    /<meta property="og:url" content="https:\/\/askstage.tv\/show\/k7f2xm" \/>/,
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
    ASKSTAGE_API_ORIGIN: 'https://api.example',
    ASKSTAGE_APP: {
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

  let r = await get('/show/k7f2xm');
  assert.equal(r.headers.get('X-Robots-Tag'), null);
  assert.equal(r.headers.get('ETag'), null);
  assert.equal(r.headers.get('Content-Length'), null);
  assert.match(
    await r.text(),
    /<title>Friday Q&amp;A · AskStage.tv<\/title>.*rel="canonical"/s,
  );

  r = await get('/show/k7f2xm/q/q_AbCdEf0123456789xY/stale-slug');
  assert.equal(r.status, 200);
  assert.equal(r.headers.get('X-Robots-Tag'), null);
  assert.match(
    await r.text(),
    /rel="canonical" href="https:\/\/askstage.tv\/show\/k7f2xm\/q\/q_AbCdEf0123456789xY\/how-do-you-price-a-sponsorship"/,
  );

  r = await get('/show/k7f2xm/q/q_bbbbbbbbbbbbbbbbbb');
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');
  assert.equal(await r.text(), doc);

  answer = { show: { ...publicShow, visibility: 'unlisted' } };
  r = await get('/show/k7f2xm');
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');
  assert.match(
    await r.text(),
    /<title>Friday Q&amp;A · AskStage.tv<\/title>.*name="robots" content="noindex"/s,
  );

  const before = reads;
  // Across the Studio release the landing forwards the old host page and
  // Studio's (worker.mjs forwardedShowRoute); neither reads the public page.
  for (const page of [
    '/host/k7f2xm',
    '/studio/show/k7f2xm',
    '/studio/show/k7f2xm/edit',
  ]) {
    r = await get(page);
    assert.equal(r.headers.get('X-Robots-Tag'), 'noindex', page);
    assert.equal(await r.text(), doc, page);
  }
  assert.equal(reads, before, 'Studio pages read nothing');

  // HEAD of a public page reads too and gets the same robots header, unrewritten.
  answer = { show: publicShow };
  env.ASKSTAGE_APP.fetch = () =>
    new Response(null, { headers: { 'Content-Type': 'text/html' } });
  r = await get('/show/k7f2xm', 'HEAD');
  assert.equal(r.headers.get('X-Robots-Tag'), null);
  assert.equal(await r.text(), '');

  // A per-show document is never revalidated against index.html's validator.
  let forwarded;
  env.ASKSTAGE_APP.fetch = (req) => {
    forwarded = req;
    return new Response(doc, { headers: { 'Content-Type': 'text/html' } });
  };
  r = await dispatcher.fetch(
    new Request('https://askstage.tv/show/k7f2xm', {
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
  env.ASKSTAGE_APP.fetch = () =>
    new Response(null, { status: 304, headers: { ETag: '"app"' } });
  r = await get('/show/k7f2xm');
  assert.equal(r.status, 304);
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');

  // The channel link and profile are app documents, noindex in the MVP, never read.
  env.ASKSTAGE_APP.fetch = () =>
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
    new Request('https://askstage-tv.account.workers.dev/show/k7f2xm', {
      headers: { Accept: 'text/html' },
    }),
    env,
  );
  assert.equal(r.headers.get('X-Robots-Tag'), 'noindex');
  const preview = await r.text();
  assert.doesNotMatch(preview, /rel="canonical"/);
  assert.match(preview, /name="robots" content="noindex"/);
});
