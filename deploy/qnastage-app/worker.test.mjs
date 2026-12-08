import assert from 'node:assert/strict';
import { test } from 'node:test';
import worker, {
  askRoute,
  askShowRoute,
  channelRoute,
  pages,
  questionRoute,
  studioPageRoute,
} from './worker.mjs';

function harness(status = 404) {
  const calls = [];
  return {
    calls,
    env: {
      ASSETS: {
        async fetch(request) {
          const url = new URL(request.url);
          calls.push([url.pathname, url.search, request.method]);
          return url.pathname === '/index.html'
            ? new Response('APP', {
                headers: { 'Content-Type': 'text/html', ETag: 'fixture' },
              })
            : new Response('ASSET', {
                status,
                headers: { 'Content-Type': 'text/javascript' },
              });
        },
      },
    },
  };
}
function request(path, method = 'GET', accept = 'text/html') {
  return new Request('https://example.invalid' + path, {
    method,
    headers: { Accept: accept },
  });
}

test('exact prefix, canonical redirect and query preservation', async () => {
  const { calls, env } = harness();
  for (const path of [
    '/',
    '/guides',
    '/abc123',
    '/en/app/',
    '/application',
    '/app2',
    '/v0/foo',
    '/__/auth/handler',
    '/checkout',
  ]) {
    assert.equal((await worker.fetch(request(path), env)).status, 404);
  }
  for (const method of ['GET', 'HEAD']) {
    const response = await worker.fetch(
      request('/app?return=%2Fx&x=1', method),
      env,
    );
    assert.equal(response.status, 308);
    assert.equal(
      response.headers.get('Location'),
      'https://example.invalid/app/?return=%2Fx&x=1',
    );
    assert.equal(await response.text(), '');
  }
  for (const method of ['POST', 'PUT', 'DELETE', 'OPTIONS']) {
    const response = await worker.fetch(request('/app/host/a', method), env);
    assert.equal(response.status, 405);
    assert.equal(response.headers.get('Allow'), 'GET, HEAD');
  }
  assert.deepEqual(calls, []);
});

test('root, assets and lazy navigation preserve method, headers and bytes', async () => {
  const { calls, env } = harness(200);
  assert.equal(await (await worker.fetch(request('/app/'), env)).text(), 'APP');
  assert.equal(
    await (await worker.fetch(request('/app/chunk-A.js?v=2'), env)).text(),
    'ASSET',
  );
  const head = await worker.fetch(request('/app/', 'HEAD'), env);
  assert.equal(await head.text(), '');
  assert.equal(head.headers.get('ETag'), 'fixture');
  assert.deepEqual(calls, [
    ['/index.html', '', 'GET'],
    ['/chunk-A.js', '?v=2', 'GET'],
    ['/index.html', '', 'HEAD'],
  ]);
  for (const method of ['GET', 'HEAD']) {
    const h = harness();
    const response = await worker.fetch(
      request('/app/studio/p/alex/bcdf23?view=room', method),
      h.env,
    );
    assert.equal(response.status, 200);
    assert.equal(await response.text(), method === 'GET' ? 'APP' : '');
    assert.deepEqual(h.calls, [
      ['/studio/p/alex/bcdf23', '?view=room', method],
      ['/index.html', '?view=room', method],
    ]);
  }
  for (const path of [
    '/app/login',
    '/app/sign-in-from-email-link',
    '/app/signed-out',
    '/app/my',
    '/app/purchases',
    '/app/admin',
    '/app/start',
    '/app/ask/qnastage',
    '/app/ask/another-team',
    '/app/ask/caf%C3%A9',
    '/app/ask/alex/2026-12-20',
    '/app/ask/alex/live',
    '/app/ask/alex/next',
    '/app/ask/caf%C3%A9/2026-12-20',
    '/app/shows',
    '/app/studio',
    '/app/studio/p/alex',
    '/app/studio/p/alex/new-show',
    '/app/studio/p/alex/BCdf23',
    '/app/studio/p/alex/bcdf23/edit',
    '/app/show',
  ]) {
    const h = harness();
    assert.equal(
      await (await worker.fetch(request(path), h.env)).text(),
      'APP',
    );
  }
});

test('serves /app/shows, the document behind the canonical qnastage.tv/shows/, with its query', async () => {
  // The qnastage.tv edge 308s /shows, /show and /show/ to /shows/ and forwards
  // /shows/ here as /app/shows; this worker itself redirects only /app.
  for (const method of ['GET', 'HEAD']) {
    const { calls, env } = harness();
    const response = await worker.fetch(
      request('/app/shows?space=a', method),
      env,
    );
    assert.equal(response.status, 200);
    assert.equal(await response.text(), method === 'GET' ? 'APP' : '');
    assert.deepEqual(calls, [
      ['/shows', '?space=a', method],
      ['/index.html', '?space=a', method],
    ]);
  }
});

test('checkout serves the document and preserves the selected tier and plan', async () => {
  const suffix = '?tier=5&plan=pack10';
  for (const method of ['GET', 'HEAD']) {
    const { calls, env } = harness();
    const response = await worker.fetch(
      request('/app/checkout' + suffix, method),
      env,
    );
    assert.equal(response.status, 200);
    assert.equal(await response.text(), method === 'GET' ? 'APP' : '');
    assert.deepEqual(calls, [
      ['/checkout', suffix, method],
      ['/index.html', suffix, method],
    ]);
  }
});

test('missing assets, API/auth namespaces and errors never become HTML success', async () => {
  for (const path of [
    '/app/missing.js',
    '/app/assets/no-extension',
    '/app/assets',
    '/app/a.b/route',
    '/app/unknown-path',
    '/app/reset-password',
    '/app/verify-email',
    '/app/abcdef',
    '/app/bcdf23',
    '/app/BCdf23',
    '/app/bcdf23/edit',
    '/app/host/abc',
    // Clean cut: /show/{code}, /studio/show/*, and older addresses are gone.
    '/app/show/bcdf23',
    '/app/show/BCdf23',
    '/app/studio/show/new',
    '/app/studio/show/bcdf23',
    '/app/studio/show/bcdf23/edit',
    '/app/host',
    '/app/host/bcdf23',
    '/app/shows/new',
    '/app/show/bcdf23/edit',
    '/app/follow-up/bcdf23',
    '/app/follow-up/abc',
    '/app/studio/p/alex/bcdf23/extra',
    '/app/studio/p/alex/abcdef',
    '/app/studio/bcdf23',
    '/app/studio/p/alex/new-show/extra',
    '/app/ask/alex/q',
    '/app/ask/alex/2026-12-20/extra',
    '/app/Host/bcdf23',
    '/app/Checkout',
    '/app/Purchases',
    '/app/purchases/extra',
    '/app/checkout/review',
    '/app/spaces/x/settings/sso/extra',
    // Company SSO pages are not routed (qnastage#141).
    '/app/sso',
    '/app/sso/callback',
    '/app/sso/setup',
    '/app/spaces/opaque.id/settings/sso',
    '/app/space/group/opaque-id/settings/sso',
  ]) {
    const h = harness();
    assert.equal((await worker.fetch(request(path), h.env)).status, 404);
    assert.equal(h.calls.length, 1);
  }
  for (const path of [
    '/app/__',
    '/app/__/auth/handler',
    '/app/%5f%5f/auth/handler',
    '/app/v0',
    '/app/v0/test',
    '/app/api/test',
    '/app/a%2Fb',
    '/app/%5cb',
    '/app/a%2eb',
    '/app/a%00b',
    '/app/%',
    '/app/%c0%af',
  ]) {
    const h = harness();
    assert.equal((await worker.fetch(request(path), h.env)).status, 404);
    assert.deepEqual(h.calls, []);
  }
  for (const status of [403, 500, 503]) {
    const h = harness(status);
    assert.equal(
      (await worker.fetch(request('/app/studio/p/alex/bcdf23'), h.env)).status,
      status,
    );
    assert.equal(h.calls.length, 1);
  }
  for (const accept of [
    '',
    '*/*',
    'application/json',
    'text/html;q=0',
    'text/html;q=0.00',
  ]) {
    const h = harness();
    assert.equal(
      (
        await worker.fetch(
          request('/app/studio/p/alex/bcdf23', 'GET', accept),
          h.env,
        )
      ).status,
      404,
    );
    assert.equal(h.calls.length, 1);
  }
  const h = harness();
  assert.equal(
    (await worker.fetch(new Request('https://example.invalid/app/x'), h.env))
      .status,
    404,
  );
});

test('channel link and public question pages serve the app', async () => {
  const served = [
    '/app/youtube/@TheCreator',
    '/app/youtube/@the.creator-1/profile',
    '/app/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY',
    '/app/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY/how-do-you-price-a-sponsorship',
    '/app/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY/Some_Stale-Slug',
  ];
  for (const path of served) {
    const { env } = harness();
    assert.equal((await worker.fetch(request(path), env)).status, 200, path);
  }
  const refused = [
    '/app/youtube/TheCreator',
    '/app/youtube/@@TheCreator',
    '/app/youtube/@The Creator',
    '/app/youtube/@;x=1',
    '/app/youtube/@',
    '/app/youtube/@TheCreator/videos',
    '/app/youtube/@a/b/profile',
    '/app/show/bcdf23/q/q_AbCdEf0123456789xY',
    '/app/ask/alex/live/q/q_AbCdEf0123456789xY',
    '/app/ask/alex/next/q/q_AbCdEf0123456789xY',
    '/app/ask/alex/2026-12-20/q/q_short',
    '/app/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY/slug/extra',
    '/app/ask/alex/2026-12-20/q',
  ];
  for (const path of refused) {
    const { env } = harness();
    assert.equal((await worker.fetch(request(path), env)).status, 404, path);
  }
});

test('question IDs keep their case: the route never folds them', () => {
  assert.match('/ask/alex/2026-12-20/q/q_AbCdEf0123456789xY', questionRoute);
  assert.match('/ask/alex/2026-12-20/q/q_abcdef0123456789xy', questionRoute);
  assert.doesNotMatch('/show/bcdf23/q/q_AbCdEf0123456789xY', questionRoute);
  assert.match('/youtube/@TheCreator', channelRoute);
  assert.match('/youtube/@TheCreator/profile', channelRoute);
  assert.doesNotMatch('/youtube/@TheCreator/', channelRoute);
});

test('CTA show routes and handle-based Studio routes match; legacy /show/* and /studio/show/* are gone', () => {
  assert.equal(pages.has('/studio'), true);
  for (const path of [
    '/host',
    '/shows/new',
    '/sso',
    '/sso/callback',
    '/sso/setup',
  ])
    assert.equal(pages.has(path), false, path);
  for (const path of ['/ask/alex', '/ask/café-studio'])
    assert.equal(askRoute.test(path), true, path);
  for (const path of [
    '/ask/alex/2026-12-20',
    '/ask/alex/live',
    '/ask/alex/next',
    '/ask/alex/home-studios',
  ])
    assert.equal(askShowRoute.test(path), true, path);
  for (const path of ['/ask/alex/q', '/show/bcdf23', '/bcdf23'])
    assert.equal(askShowRoute.test(path), false, path);
  for (const path of [
    '/studio/p/alex',
    '/studio/p/alex/new-show',
    '/studio/p/alex/bcdf23',
    '/studio/p/alex/bcdf23/edit',
  ])
    assert.equal(studioPageRoute.test(path), true, path);
  for (const path of [
    '/show/bcdf23',
    '/studio/show/bcdf23',
    '/studio/show/bcdf23/edit',
    '/studio/show/new',
    '/bcdf23',
    '/host/bcdf23',
    '/follow-up/bcdf23',
    '/show/bcdf23/edit',
    '/studio/bcdf23',
    '/studio/p/alex/bcdf23/extra',
    '/xshow/bcdf23',
  ])
    assert.equal(studioPageRoute.test(path), false, path);
});
