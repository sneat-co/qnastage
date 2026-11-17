import assert from 'node:assert/strict';
import test from 'node:test';
import dispatcher from './dispatch.mjs';

const origin = 'https://askstage.tv';
const mediaPolicy = 'geolocation=(), microphone=(self), camera=(self), interest-cohort=()';
const marketingPolicy = 'geolocation=(), microphone=(), camera=(), interest-cohort=()';
const html = '<!doctype html><askstage-root></askstage-root>';

function bindings(app, marketing = () => new Response(null, { status: 404 })) {
  return {
    ASKSTAGE_APP: { fetch: app },
    MARKETING_ASSETS: { fetch: marketing },
  };
}

const expectedDocuments = [
  '/k7f2xm',
  '/K7F2XM/edit',
  '/host',
  '/host/K7F2XM',
  '/shows',
  '/shows/new',
  '/my',
  '/signed-out',
  '/login',
  '/sign-in-from-email-link',
  '/sso',
  '/sso/callback',
  '/sso/setup',
  '/spaces/a-space/settings/sso',
  '/space/team/a-space/settings/sso',
];

test('permits the registered documents at root and under /app with their original query', async () => {
  for (const root of expectedDocuments) {
    for (const path of [root, '/app' + root, '/app' + root + '/']) {
      const query = '?lang=pt-BR&return=%2Fk7f2xm%2Fedit&x=a+b';
      const request = new Request(origin + path + query, {
        headers: { Accept: 'text/html,application/xhtml+xml', 'If-None-Match': '"site"' },
      });
      let forwarded = 0;
      const env = bindings((upstream) => {
        forwarded += 1;
        assert.equal(upstream.url, origin + '/app' + root + query);
        assert.equal(upstream.headers.get('Accept'), request.headers.get('Accept'));
        assert.equal(upstream.headers.get('If-None-Match'), '"site"');
        return new Response(html, {
          headers: { 'Content-Type': 'text/html; charset=utf-8', ETag: '"app"' },
        });
      }, () => assert.fail(`marketing received ${path}`));
      const response = await dispatcher.fetch(request, env);
      assert.equal(forwarded, 1);
      assert.equal(await response.text(), html);
      assert.equal(response.headers.get('Permissions-Policy'), mediaPolicy);
      assert.equal(response.headers.get('ETag'), '"app"');
      assert.equal(request.url, origin + path + query);
    }
  }
});

test('forwards both home forms, preserves the upstream redirect, and negotiates plain GET/HEAD', async () => {
  for (const [method, path, accept] of [
    ['GET', '/app'], ['GET', '/app/'], ['HEAD', '/app/'],
    ['GET', '/k7f2xm', '*/*'], ['HEAD', '/k7f2xm/edit'],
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
    assert.equal(response.headers.get('Location'), redirected ? origin + '/app/' + query : null);
    assert.equal(response.headers.get('Permissions-Policy'), redirected ? null : mediaPolicy);
    assert.equal(await response.text(), redirected || method === 'HEAD' ? '' : html);
    assert.equal(request.headers.get('Accept'), accept ?? null);
  }
});

test('forwards checkout documents with their tier and plan on GET and HEAD', async () => {
  const query = '?tier=fixture%2Dtier&plan=fixture+plan';
  for (const path of ['/checkout', '/app/checkout', '/app/checkout/']) {
    for (const method of ['GET', 'HEAD']) {
      const headers = method === 'GET'
        ? { Accept: 'text/html,application/xhtml+xml', 'Sec-Fetch-Mode': 'navigate' }
        : { Accept: '*/*' };
      const request = new Request(origin + path + query, { method, headers });
      const env = bindings((forwarded) => {
        assert.equal(forwarded.url, origin + '/app/checkout' + query);
        assert.equal(forwarded.method, method);
        assert.equal(forwarded.headers.get('Accept'), method === 'GET' ? headers.Accept : 'text/html');
        assert.equal(forwarded.headers.get('Sec-Fetch-Mode'), request.headers.get('Sec-Fetch-Mode'));
        return new Response(method === 'GET' ? html : null, {
          headers: { 'Content-Type': 'text/html' },
        });
      }, () => assert.fail(`marketing received ${method} ${path}`));
      const response = await dispatcher.fetch(request, env);
      assert.equal(response.status, 200);
      assert.equal(await response.text(), method === 'GET' ? html : '');
      assert.equal(request.url, origin + path + query);
    }
  }
});

test('keeps an upstream checkout miss terminal', async () => {
  const missing = new Response('not found', {
    status: 404,
    headers: { 'Content-Type': 'text/html' },
  });
  const request = new Request(origin + '/checkout', { headers: { Accept: 'text/html' } });
  const env = bindings((forwarded) => {
    assert.equal(forwarded.url, origin + '/app/checkout');
    return missing;
  }, () => assert.fail('a checkout document miss must not fall through to marketing'));
  assert.equal(await dispatcher.fetch(request, env), missing);
  assert.equal(missing.headers.get('Permissions-Policy'), null);
});

test('preserves a non-HTML Accept value and serves no media policy on non-document responses', async () => {
  for (const [status, type] of [[200, 'application/json'], [404, 'text/html'], [503, null]]) {
    const response = new Response('upstream', {
      status,
      headers: type ? { 'Content-Type': type } : {},
    });
    const request = new Request(origin + '/k7f2xm', { headers: { Accept: 'application/json' } });
    const env = bindings((forwarded) => {
      assert.equal(forwarded.headers.get('Accept'), 'application/json');
      return response;
    });
    assert.equal(await dispatcher.fetch(request, env), response);
    assert.equal(response.headers.get('Permissions-Policy'), null);
  }
});

test('delegates app files and unknown app lookups to the manifest without changing the response', async () => {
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
    const response = new Response(null, { status, headers: { 'X-App-Asset': 'fixture' } });
    const env = bindings((forwarded) => {
      assert.equal(forwarded, request);
      return response;
    }, () => assert.fail('an app lookup must not fall through to marketing'));
    assert.equal(await dispatcher.fetch(request, env), response);
    assert.equal(response.headers.get('Permissions-Policy'), null);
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
    ['GET', '/HOST/k7f2xm', 404],
    ['GET', '/k7f2xm/EDIT', 404],
    ['GET', '/k7f2xm/edit/extra', 404],
    ['GET', '/k7f2xm/', 404],
    ['GET', '/i7f2xm', 404],
    ['GET', '/k7f2x', 404],
    ['GET', '/k7f2xmm', 404],
    ['GET', '/spaces/a/settings/sso/extra', 404],
    ['GET', '/es/app/login', 404],
    ['GET', '/checkout/', 404],
    ['GET', '/checkout/extra', 404],
    ['GET', '/v0/askstage/room_enter', 404],
    ['GET', '/api/askstage/room_enter', 404],
    ['GET', '/__/auth/handler?flow=fixture', 404],
    ['GET', '/app/v0/askstage/room_enter', 404],
    ['GET', '/app/api/askstage/room_enter', 404],
    ['GET', '/app/%61pi/askstage/room_enter', 404],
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
    ['OPTIONS', '/app/login', 405],
  ]) {
    const request = new Request(origin + path, { method });
    const response = new Response(method === 'HEAD' ? null : 'existing marketing response', {
      status,
      headers: { 'Permissions-Policy': marketingPolicy, 'Content-Language': 'es' },
    });
    const env = bindings(() => assert.fail(`app received ${method} ${path}`), (forwarded) => {
      assert.equal(forwarded, request);
      return response;
    });
    assert.equal(await dispatcher.fetch(request, env), response);
  }
});
