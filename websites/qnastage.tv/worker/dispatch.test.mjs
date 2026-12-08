import assert from 'node:assert/strict';
import test from 'node:test';
import fs from 'node:fs';
import dispatcher from './dispatch.mjs';

const origin = 'https://askstage.tv';
const mediaPolicy =
  'geolocation=(), microphone=(self), camera=(self), interest-cohort=()';
const marketingPolicy =
  'geolocation=(), microphone=(), camera=(), interest-cohort=()';
const html = '<!doctype html><qnastage-root></qnastage-root>';

function bindings(app, marketing = () => new Response(null, { status: 404 })) {
  return {
    QNASTAGE_APP: { fetch: app },
    MARKETING_ASSETS: { fetch: marketing },
  };
}

const expectedDocuments = [
  '/ask/alex/2026-12-20',
  '/ask/alex/live',
  '/ask/alex/next',
  '/studio',
  '/studio/p/alex',
  '/studio/p/alex/new-show',
  '/studio/p/alex/K7F2XM',
  '/studio/p/alex/K7F2XM/edit',
  '/my',
  '/signed-out',
  '/login',
  '/sign-in-from-email-link',
  '/ask/qnastage',
  '/ask/askstage',
  '/ask/another-team',
  '/ask/caf%C3%A9-studio',
];

test('permits the registered documents at root and under /app with their original query', async () => {
  for (const root of expectedDocuments) {
    for (const path of [root, '/app' + root, '/app' + root + '/']) {
      const query = '?lang=pt-BR&return=%2Fk7f2xm%2Fedit&x=a+b';
      const request = new Request(origin + path + query, {
        headers: {
          Cookie: 'sid=fixture',
          Authorization: 'Bearer fixture',
          Accept: 'text/html,application/xhtml+xml',
          'If-None-Match': '"site"',
        },
      });
      let forwarded = 0;
      const env = bindings(
        (upstream) => {
          forwarded += 1;
          assert.equal(upstream.headers.has('Cookie'), false);
          assert.equal(upstream.headers.has('Authorization'), false);
          assert.equal(upstream.url, origin + '/app' + root + query);
          assert.equal(
            upstream.headers.get('Accept'),
            request.headers.get('Accept'),
          );
          // A per-show or Ask page is never revalidated (its head depends on it).
          assert.equal(
            upstream.headers.get('If-None-Match'),
            /^\/(?:show|ask)\/[^/]+/.test(root) ? null : '"site"',
          );
          return new Response(html, {
            headers: {
              'Content-Type': 'text/html; charset=utf-8',
              ETag: '"app"',
            },
          });
        },
        () => assert.fail(`marketing received ${path}`),
      );
      const response = await dispatcher.fetch(request, env);
      assert.equal(forwarded, 1);
      assert.equal(await response.text(), html);
      assert.equal(response.headers.get('Permissions-Policy'), mediaPolicy);
      assert.equal(response.headers.get('ETag'), '"app"');
      assert.equal(response.headers.get('X-Frame-Options'), 'SAMEORIGIN');
      assert.equal(response.headers.get('X-Content-Type-Options'), 'nosniff');
      assert.equal(
        response.headers.get('Referrer-Policy'),
        'strict-origin-when-cross-origin',
      );
      assert.equal(
        response.headers.get('Strict-Transport-Security'),
        'max-age=31536000',
      );
      assert.equal(request.url, origin + path + query);
    }
  }
});

test('Ask rejects invalid handle/slug shapes and extra segments', async () => {
  for (const path of [
    '/ask',
    '/ask/qnastage/q',
    '/ask/qnastage/2026-12-20/extra',
    '/ask/invalid%2Fhandle',
    '/ask/%ZZ',
  ]) {
    const env = bindings(() => assert.fail(`app received ${path}`));
    const response = await dispatcher.fetch(new Request(origin + path), env);
    assert.equal(response.status, 404);
  }
});

test('forwards both home forms, preserves the upstream redirect, and negotiates plain GET/HEAD', async () => {
  for (const [method, path, accept] of [
    ['GET', '/app'],
    ['GET', '/app/'],
    ['HEAD', '/app/'],
    ['GET', '/ask/alex/2026-12-20', '*/*'],
    ['HEAD', '/studio/p/alex/k7f2xm/edit'],
  ]) {
    const query = '?lang=es';
    const request = new Request(origin + path + query, {
      method,
      headers: accept ? { Accept: accept } : {},
    });
    const redirected = path === '/app';
    const upstream = bindings((forwarded) => {
      const expected = path.startsWith('/app') ? path : '/app' + path;
      assert.equal(forwarded.url, origin + expected + query);
      assert.equal(forwarded.method, method);
      assert.equal(forwarded.headers.get('Accept'), 'text/html');
      if (redirected) return Response.redirect(origin + '/app/' + query, 308);
      return new Response(method === 'HEAD' ? null : html, {
        headers: { 'Content-Type': 'text/html' },
      });
    });
    const response = await dispatcher.fetch(request, upstream);
    assert.equal(response.status, redirected ? 308 : 200);
    assert.equal(
      response.headers.get('Location'),
      redirected ? origin + '/app/' + query : null,
    );
    assert.equal(
      response.headers.get('Permissions-Policy'),
      redirected ? marketingPolicy : mediaPolicy,
    );
    assert.equal(
      await response.text(),
      redirected || method === 'HEAD' ? '' : html,
    );
    assert.equal(request.headers.get('Accept'), accept ?? null);
  }
});

test('forwards checkout documents with their tier and plan on GET and HEAD', async () => {
  const query = '?tier=fixture%2Dtier&plan=fixture+plan';
  for (const path of ['/checkout', '/app/checkout', '/app/checkout/']) {
    for (const method of ['GET', 'HEAD']) {
      const headers =
        method === 'GET'
          ? {
              Accept: 'text/html,application/xhtml+xml',
              'Sec-Fetch-Mode': 'navigate',
            }
          : { Accept: '*/*' };
      const request = new Request(origin + path + query, { method, headers });
      const env = bindings(
        (forwarded) => {
          assert.equal(forwarded.url, origin + '/app/checkout' + query);
          assert.equal(forwarded.method, method);
          assert.equal(
            forwarded.headers.get('Accept'),
            method === 'GET' ? headers.Accept : 'text/html',
          );
          assert.equal(
            forwarded.headers.get('Sec-Fetch-Mode'),
            request.headers.get('Sec-Fetch-Mode'),
          );
          return new Response(method === 'GET' ? html : null, {
            headers: { 'Content-Type': 'text/html' },
          });
        },
        () => assert.fail(`marketing received ${method} ${path}`),
      );
      const response = await dispatcher.fetch(request, env);
      assert.equal(response.status, 200);
      assert.equal(await response.text(), method === 'GET' ? html : '');
      assert.equal(request.url, origin + path + query);
    }
  }
});

test('forwards /start ("Host your AMA") to the app document with its query', async () => {
  const query = '?channel=%40creator&platform=youtube&code=ASK7QX2P&lang=de';
  for (const path of ['/start', '/app/start']) {
    const env = bindings(
      (forwarded) => {
        assert.equal(forwarded.url, origin + '/app/start' + query);
        assert.equal(forwarded.headers.get('Accept'), 'text/html');
        return new Response(html, { headers: { 'Content-Type': 'text/html' } });
      },
      () => assert.fail('/start must use the app binding'),
    );
    const response = await dispatcher.fetch(
      new Request(origin + path + query),
      env,
    );
    assert.equal(response.status, 200);
  }
});

test('passes purchase-management return URLs to the full app document', async () => {
  const query = '?space=teamA&session_id=cs_test_fixture&tab=orders';
  for (const path of ['/purchases', '/app/purchases', '/app/purchases/']) {
    for (const method of ['GET', 'HEAD']) {
      const request = new Request(origin + path + query, { method });
      const env = bindings(
        (forwarded) => {
          assert.equal(forwarded.url, origin + '/app/purchases' + query);
          assert.equal(forwarded.method, method);
          assert.equal(forwarded.headers.get('Accept'), 'text/html');
          return new Response(method === 'HEAD' ? null : html, {
            headers: { 'Content-Type': 'text/html', ETag: '"shell"' },
          });
        },
        () => assert.fail('purchase documents must use the app binding'),
      );
      const response = await dispatcher.fetch(request, env);
      assert.equal(response.status, 200);
      assert.equal(response.headers.get('ETag'), '"shell"');
      assert.equal(response.headers.get('Permissions-Policy'), mediaPolicy);
      assert.equal(response.headers.get('Location'), null);
      assert.equal(await response.text(), method === 'GET' ? html : '');
    }
  }
});

test('keeps an upstream checkout miss terminal', async () => {
  const missing = new Response('not found', {
    status: 404,
    headers: { 'Content-Type': 'text/html' },
  });
  const request = new Request(origin + '/checkout', {
    headers: { Accept: 'text/html' },
  });
  const env = bindings(
    (forwarded) => {
      assert.equal(forwarded.url, origin + '/app/checkout');
      return missing;
    },
    () =>
      assert.fail(
        'a checkout document miss must not fall through to marketing',
      ),
  );
  const result = await dispatcher.fetch(request, env);
  assert.equal(result.status, missing.status);
  assert.equal(await result.text(), 'not found');
  assert.equal(result.headers.get('Permissions-Policy'), marketingPolicy);
});

test('preserves a non-HTML Accept value and keeps microphone and camera off for other responses', async () => {
  for (const [status, type] of [
    [200, 'application/json'],
    [404, 'text/html'],
    [503, null],
  ]) {
    const response = new Response('upstream', {
      status,
      headers: type ? { 'Content-Type': type } : {},
    });
    const request = new Request(origin + '/ask/alex/2026-12-20', {
      headers: { Accept: 'application/json' },
    });
    const env = bindings((forwarded) => {
      assert.equal(forwarded.headers.get('Accept'), 'application/json');
      return response;
    });
    const result = await dispatcher.fetch(request, env);
    assert.equal(result.status, status);
    assert.equal(result.headers.get('Permissions-Policy'), marketingPolicy);
  }
});

test('delegates app files and unknown app lookups to the manifest and retains its status and asset headers', async () => {
  for (const [path, status] of [
    ['/app/chunk-ABCDEFGH.js?v=1', 200],
    ['/app/favicon.svg', 200],
    ['/app/media/nested/banner.webp', 200],
    ['/app/assets/spaced%20name.woff2', 200],
    ['/app/stale-chunk.js', 404],
    ['/app/unregistered-child', 404],
    ['/app/checkout/extra', 404],
  ]) {
    const request = new Request(origin + path);
    const response = new Response(null, {
      status,
      headers: { 'X-App-Asset': 'fixture' },
    });
    const env = bindings(
      (forwarded) => {
        assert.equal(forwarded.url, request.url);
        return response;
      },
      () => assert.fail('an app lookup must not fall through to marketing'),
    );
    const result = await dispatcher.fetch(request, env);
    assert.equal(result.status, status);
    assert.equal(result.headers.get('X-App-Asset'), 'fixture');
    assert.equal(result.headers.get('Permissions-Policy'), marketingPolicy);
  }
});

test('passes marketing, exclusions and unsupported methods to the original assets binding unchanged', async () => {
  for (const [method, path, status] of [
    ['GET', '/', 200],
    ['HEAD', '/es/', 200],
    ['GET', '/pt-br/pricing/?lang=en', 200],
    ['GET', '/assets/site.css?v=hash', 200],
    ['GET', '/apple-touch-icon.png', 200],
    ['GET', '/es/unknown', 404],
    ['GET', '/pricing/', 200],
    ['GET', '/payment-and-refund-policy/', 200],
    ['GET', '/gigs/example', 404],
    ['GET', '/HOST/k7f2xm', 404],
    ['GET', '/k7f2xm/EDIT', 404],
    // No redirects: bare codes are not forwarded to the app.
    ['GET', '/k7f2xm', 404],
    ['GET', '/K7F2XM', 404],
    ['GET', '/k7f2xm/edit', 404],
    ['HEAD', '/k7f2xm', 404],
    ['GET', '/show/k7f2x', 404],
    ['GET', '/show/k7f2xm/extra', 404],
    ['GET', '/show/k7f2xm/', 404],
    ['GET', '/shows//', 404],
    ['GET', '/Shows/', 404],
    ['GET', '/shows/new/', 404],
    ['GET', '/app/%73hows/', 404],
    ['GET', '/app/%73how', 404],
    ['POST', '/shows', 405],
    ['GET', '/k7f2xm/edit/extra', 404],
    ['GET', '/k7f2xm/', 404],
    ['GET', '/i7f2xm', 404],
    ['GET', '/k7f2x', 404],
    ['GET', '/k7f2xmm', 404],
    ['GET', '/spaces/a/settings/sso/extra', 404],
    // Clean cut (A2, A3): the pre-Studio addresses are not forwarded and none
    // redirects; company SSO pages are not routed (qnastage#141).
    ['GET', '/host', 404],
    ['GET', '/host/k7f2xm', 404],
    ['GET', '/follow-up/k7f2xm', 404],
    ['GET', '/shows/new', 404],
    ['GET', '/show/k7f2xm/edit', 404],
    ['GET', '/sso', 404],
    ['GET', '/sso/callback', 404],
    ['GET', '/sso/setup', 404],
    ['GET', '/spaces/a/settings/sso', 404],
    ['GET', '/space/team/a/settings/sso', 404],
    ['GET', '/es/app/login', 404],
    ['GET', '/checkout/', 404],
    ['GET', '/checkout/extra', 404],
    ['GET', '/v0/qnastage/room_enter', 404],
    ['GET', '/api/qnastage/room_enter', 404],
    ['GET', '/__/auth/handler?flow=fixture', 404],
    ['GET', '/app/v0/qnastage/room_enter', 404],
    ['GET', '/app/api/qnastage/room_enter', 404],
    ['GET', '/app/%61pi/qnastage/room_enter', 404],
    ['GET', '/app/%73hows', 404],
    ['GET', '/app/__/auth/handler', 404],
    ['GET', '/app/%2Fhost', 404],
    ['GET', '/app/%00host', 404],
    ['GET', '/app/%E0%A4%A', 404],
    ['GET', '/app//host', 404],
    ['GET', '/app/index.html', 404],
    ['GET', '/app/%69ndex.html', 404],
    ['GET', '/app/nested/deep.html', 404],
    ['POST', '/k7f2xm/edit', 405],
    ['POST', '/checkout', 405],
    ['POST', '/purchases', 405],
    ['OPTIONS', '/app/purchases', 405],
    ['GET', '/purchases/extra', 404],
    ['OPTIONS', '/app/login', 405],
  ]) {
    const request = new Request(origin + path, { method });
    const response = new Response(
      method === 'HEAD' ? null : 'existing marketing response',
      {
        status,
        headers: {
          'Permissions-Policy': marketingPolicy,
          'Content-Language': 'es',
        },
      },
    );
    const env = bindings(
      () => assert.fail(`app received ${method} ${path}`),
      (forwarded) => {
        assert.equal(forwarded, request);
        return response;
      },
    );
    assert.equal(await dispatcher.fetch(request, env), response);
  }
});
test('keeps the existing noindex rule on the workers.dev checkout', async () => {
  const response = await dispatcher.fetch(
    new Request('https://qnastage-tv.account.workers.dev/checkout'),
    { QNASTAGE_APP: { fetch: () => new Response('checkout') } },
  );
  assert.equal(response.headers.get('X-Robots-Tag'), 'noindex');
});

test('marks every per-show page noindex at the edge, and only those', async () => {
  const env = {
    QNASTAGE_APP: {
      fetch: () =>
        new Response('<html></html>', {
          headers: { 'Content-Type': 'text/html' },
        }),
    },
  };
  for (const page of [
    '/ask/alex/2026-12-20',
    '/ask/alex/live',
    '/ask/alex/next',
    '/studio/p/alex',
    '/studio/p/alex/new-show',
    '/studio/p/alex/k7f2xm',
    '/studio/p/alex/k7f2xm/edit',
  ])
    for (const path of [page, `/app${page}`, `/app${page}/`]) {
      const response = await dispatcher.fetch(
        new Request(`${origin}${path}`),
        env,
      );
      assert.equal(response.headers.get('X-Robots-Tag'), 'noindex', path);
    }
  // The shows page is not a per-show page.
  for (const path of ['/shows/', '/app/shows/']) {
    const shows = await dispatcher.fetch(
      new Request(`${origin}${path}`),
      env,
    );
    assert.equal(shows.status, 200, path);
    assert.equal(shows.headers.get('X-Robots-Tag'), null, path);
  }
});

test('forwards flat app bundle assets while retaining request and response caching data', async () => {
  for (const [path, contentType] of [
    ['/app/main-XY3N9GFB.js', 'text/javascript'],
    ['/app/chunk-ARXH5OP4.js', 'text/javascript'],
    ['/app/styles-OP4Y9JPA.css', 'text/css'],
  ]) {
    const request = new Request(origin + path + '?v=7', {
      headers: { 'If-None-Match': '"previous"' },
    });
    const response = await dispatcher.fetch(request, {
      QNASTAGE_APP: {
        fetch(appRequest) {
          assert.equal(appRequest.url, request.url);
          assert.equal(appRequest.headers.get('If-None-Match'), '"previous"');
          return new Response('asset', {
            headers: { 'Content-Type': contentType, ETag: '"next"' },
          });
        },
      },
    });
    assert.equal(response.headers.get('Content-Type'), contentType);
    assert.equal(response.headers.get('ETag'), '"next"');
    assert.equal(await response.text(), 'asset');
  }
});

test('keeps upstream misses, revalidation and errors terminal', async () => {
  for (const [path, status] of [
    ['/checkout', 404],
    ['/app/chunk-MISSING.js', 404],
    ['/app/styles-CACHED.css', 304],
    ['/app/checkout', 503],
  ]) {
    const response = await dispatcher.fetch(new Request(origin + path), {
      QNASTAGE_APP: { fetch: () => new Response(null, { status }) },
      MARKETING_ASSETS: {
        fetch: () => assert.fail('unexpected marketing fallback'),
      },
    });
    assert.equal(response.status, status);
  }
});

test('revalidating an app document preserves the cached media policy', async () => {
  const url = origin + '/studio';
  const cached = await dispatcher.fetch(
    new Request(url),
    bindings(
      () =>
        new Response(html, {
          headers: { 'Content-Type': 'text/html', ETag: '"shell"' },
        }),
    ),
  );
  assert.equal(cached.headers.get('Permissions-Policy'), mediaPolicy);
  const validated = await dispatcher.fetch(
    new Request(url, {
      headers: { 'If-None-Match': '"shell"' },
    }),
    bindings((upstream) => {
      assert.equal(upstream.headers.get('If-None-Match'), '"shell"');
      return new Response(null, { status: 304, headers: { ETag: '"shell"' } });
    }),
  );
  assert.equal(validated.status, 304);
  assert.equal(validated.headers.get('ETag'), cached.headers.get('ETag'));
  assert.equal(validated.headers.has('Permissions-Policy'), false);
});

test('no landing page is shadowed by an app prefix or a bare code', () => {
  // Landing top-level names (locale prefixes included: they are folders here)
  // must not collide with the app's code prefixes.
  const publicDir = new URL('../public/', import.meta.url);
  for (const entry of fs.readdirSync(publicDir)) {
    const name = entry.replace(/\.[^.]+$/, '');
    assert.equal(['show', 'shows', 'studio'].includes(name), false, entry);
  }
});

test('/shows, /show and /show/ redirect (308) to the canonical /shows/ at the edge, keeping the query', async () => {
  // Founder, 2026-11-19: "/shows, /show and /show/ all redirect (308) to /shows/".
  for (const path of ['/shows', '/show', '/show/']) {
    for (const method of ['GET', 'HEAD']) {
      const env = bindings(
        () => assert.fail(`app received ${path}`),
        () => assert.fail(`marketing received ${path}`),
      );
      const response = await dispatcher.fetch(
        new Request(origin + path + '?space=a&x=1', {
          method,
          headers: { Accept: 'text/html' },
        }),
        env,
      );
      assert.equal(response.status, 308, path);
      assert.equal(
        response.headers.get('Location'),
        origin + '/shows/?space=a&x=1',
      );
      assert.equal(
        response.headers.get('Strict-Transport-Security'),
        'max-age=31536000',
      );
      assert.equal(response.headers.get('X-Robots-Tag'), null);
      assert.equal(await response.text(), '');
    }
  }
  const preview = await dispatcher.fetch(
    new Request('https://qnastage-tv.account.workers.dev/show'),
    {},
  );
  assert.equal(
    preview.headers.get('Location'),
    'https://qnastage-tv.account.workers.dev/shows/',
  );
  assert.equal(preview.headers.get('X-Robots-Tag'), 'noindex');
});

test('serves the canonical /shows/ as the app document; the /app aliases stay app documents', async () => {
  // The app of any release serves its shows page at /app/shows, so the edge
  // forwards /shows/ there whichever app release is live.
  for (const [path, upstreamPath] of [
    ['/shows/', '/app/shows'],
    ['/app/shows', '/app/shows'],
    ['/app/shows/', '/app/shows'],
    ['/app/show', '/app/show'],
    ['/app/show/', '/app/show'],
  ]) {
    for (const method of ['GET', 'HEAD']) {
      let forwarded = '';
      const env = bindings(
        (upstream) => {
          forwarded = upstream.url;
          assert.equal(upstream.headers.get('Accept'), 'text/html');
          return new Response(method === 'HEAD' ? null : html, {
            headers: { 'Content-Type': 'text/html' },
          });
        },
        () => assert.fail(`marketing received ${path}`),
      );
      const response = await dispatcher.fetch(
        new Request(origin + path + '?x=1', { method }),
        env,
      );
      assert.equal(forwarded, origin + upstreamPath + '?x=1', path);
      assert.equal(response.status, 200);
      assert.equal(response.headers.get('Permissions-Policy'), mediaPolicy);
      assert.equal(response.headers.get('X-Robots-Tag'), null);
      assert.equal(await response.text(), method === 'HEAD' ? '' : html);
    }
  }
});

test('the landing forwards Studio to the app and never the legacy /show/* or /studio/show/* paths (clean cut)', async () => {
  const studio = [
    '/studio',
    '/studio/p/alex',
    '/studio/p/alex/new-show',
    '/studio/p/alex/k7f2xm',
    '/studio/p/alex/k7f2xm/edit',
  ];
  const old = [
    '/show/k7f2xm',
    '/show/k7f2xm/q/q_AbCdEf0123456789xY',
    '/studio/show/new',
    '/studio/show/k7f2xm',
    '/studio/show/k7f2xm/edit',
    '/host',
    '/host/k7f2xm',
    '/follow-up/k7f2xm',
    '/shows/new',
    '/show/k7f2xm/edit',
  ];
  const app = [];
  const env = {
    MARKETING_ASSETS: { fetch: () => new Response(null, { status: 404 }) },
    QNASTAGE_APP: {
      fetch: (r) => {
        app.push(new URL(r.url).pathname);
        return new Response(html, { headers: { 'Content-Type': 'text/html' } });
      },
    },
  };
  for (const path of studio) {
    const response = await dispatcher.fetch(
      new Request(origin + path, { headers: { Accept: 'text/html' } }),
      env,
    );
    assert.equal(response.status, 200, path);
    if (path.startsWith('/studio/p/'))
      assert.equal(response.headers.get('X-Robots-Tag'), 'noindex', path);
  }
  assert.deepEqual(
    app,
    studio.map((path) => '/app' + path),
  );
  for (const path of old) {
    const response = await dispatcher.fetch(
      new Request(origin + path, { headers: { Accept: 'text/html' } }),
      env,
    );
    assert.equal(response.status, 404, path);
    assert.equal(response.headers.get('Location'), null, path);
  }
  assert.equal(app.length, studio.length, 'no old path reaches the app');
});

test('legacy and www hosts 301-redirect to askstage.tv without loops', async () => {
  const cases = [
    ['https://qnastage.tv/', 'https://askstage.tv/'],
    [
      'https://qnastage.tv/show/abc123?lang=de',
      'https://askstage.tv/show/abc123?lang=de',
    ],
    ['https://www.qnastage.tv/pricing/', 'https://askstage.tv/pricing/'],
    ['https://www.askstage.tv/how-it-works/', 'https://askstage.tv/how-it-works/'],
  ];
  for (const [from, want] of cases) {
    const response = await dispatcher.fetch(
      new Request(from),
      bindings(() => new Response('unexpected')),
    );
    assert.equal(response.status, 301, from);
    assert.equal(response.headers.get('Location'), want, from);
    // Following the Location must not redirect again.
    const follow = await dispatcher.fetch(
      new Request(want),
      bindings(() => new Response(html, { headers: { 'Content-Type': 'text/html' } })),
    );
    assert.notEqual(follow.status, 301, want);
  }
});

test('admin and private offer documents are noindex and suppress referrers', async () => {
  for (const path of ['/admin', '/purchases?plan=pack5&packOffer=offer']) {
    const response = await dispatcher.fetch(
      new Request(origin + path),
      bindings(
        () => new Response(html, { headers: { 'Content-Type': 'text/html' } }),
      ),
    );
    assert.equal(response.status, 200);
    assert.equal(response.headers.get('X-Robots-Tag'), 'noindex');
    assert.equal(response.headers.get('Referrer-Policy'), 'no-referrer');
  }
});
