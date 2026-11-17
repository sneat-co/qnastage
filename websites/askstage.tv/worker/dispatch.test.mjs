import assert from 'node:assert/strict';
import test from 'node:test';
import worker from './dispatch.mjs';

const origin = 'https://askstage.tv';

test('forwards only exact checkout documents with their full query on GET and HEAD', async () => {
  const query = '?tier=5&plan=monthly&plan=single&source=a%2Bb';
  for (const path of ['/checkout', '/app/checkout']) {
    for (const method of ['GET', 'HEAD']) {
      const request = new Request(origin + path + query, {
        method,
        headers: { Cookie: 'test=ignored', Authorization: 'Bearer fixture' },
      });
      const response = await worker.fetch(request, {
        ASKSTAGE_APP: {
          fetch(appRequest) {
            assert.equal(appRequest.url, origin + '/app/checkout' + query);
            assert.equal(appRequest.method, method);
            assert.equal(appRequest.headers.has('Accept'), false);
            assert.equal(appRequest.headers.has('Cookie'), false);
            assert.equal(appRequest.headers.has('Authorization'), false);
            return new Response(method === 'GET' ? '<main>Plan review</main>' : null, {
              headers: { 'Content-Type': 'text/html; charset=utf-8', ETag: '"checkout"' },
            });
          },
        },
      });
      assert.equal(response.status, 200);
      assert.equal(response.headers.get('Content-Type'), 'text/html; charset=utf-8');
      assert.equal(response.headers.get('ETag'), '"checkout"');
      assert.equal(response.headers.get('X-Content-Type-Options'), 'nosniff');
      assert.equal(response.headers.get('Referrer-Policy'), 'strict-origin-when-cross-origin');
      assert.equal(response.headers.get('X-Frame-Options'), 'SAMEORIGIN');
      assert.equal(
        response.headers.get('Permissions-Policy'),
        'geolocation=(), microphone=(), camera=(), interest-cohort=()',
      );
      assert.equal(response.headers.get('Strict-Transport-Security'), 'max-age=31536000');
      assert.equal(response.headers.get('X-Robots-Tag'), null);
      assert.equal(await response.text(), method === 'GET' ? '<main>Plan review</main>' : '');
    }
  }
});

test('keeps the existing noindex rule on the workers.dev checkout', async () => {
  const response = await worker.fetch(
    new Request('https://askstage-tv.account.workers.dev/checkout'),
    { ASKSTAGE_APP: { fetch: () => new Response('checkout') } },
  );
  assert.equal(response.headers.get('X-Robots-Tag'), 'noindex');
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
    const response = await worker.fetch(request, {
      ASKSTAGE_APP: {
        fetch(appRequest) {
          assert.equal(appRequest.url, request.url);
          assert.equal(appRequest.headers.get('If-None-Match'), '"previous"');
          return new Response('asset', { headers: { 'Content-Type': contentType, ETag: '"next"' } });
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
    const response = await worker.fetch(new Request(origin + path), {
      ASKSTAGE_APP: { fetch: () => new Response(null, { status }) },
      MARKETING_ASSETS: { fetch: () => assert.fail('unexpected marketing fallback') },
    });
    assert.equal(response.status, status);
  }
});

test('passes marketing, all other documents, malformed paths and unsupported methods through unchanged', async () => {
  for (const [method, path, status] of [
    ['GET', '/', 200],
    ['HEAD', '/es/', 200],
    ['GET', '/fr/pricing/?lang=en', 200],
    ['GET', '/assets/site.css?v=hash', 200],
    ['GET', '/favicon.svg', 200],
    ['GET', '/llms.txt', 200],
    ['GET', '/es/unknown', 404],
    ['GET', '/k7f2xm', 404],
    ['GET', '/host/k7f2xm', 404],
    ['GET', '/login', 404],
    ['GET', '/sso', 404],
    ['GET', '/api/askstage', 404],
    ['GET', '/__/auth/handler', 404],
    ['GET', '/app', 404],
    ['GET', '/app/', 404],
    ['GET', '/app/index.html', 404],
    ['GET', '/app/nested/index.html', 404],
    ['GET', '/app/login', 404],
    ['GET', '/app/sso', 404],
    ['GET', '/app/k7f2xm', 404],
    ['GET', '/app/checkout/', 404],
    ['GET', '/checkout/', 404],
    ['GET', '/checkout/extra', 404],
    ['GET', '/app/checkout/extra', 404],
    ['GET', '/es/checkout', 404],
    ['GET', '/app/%63heckout', 404],
    ['GET', '/app//checkout', 404],
    ['GET', '/app/%2Fcheckout', 404],
    ['GET', '/app/%E0%A4%A', 404],
    ['GET', '/app/nested/chunk.js', 404],
    ['GET', '/app/chunk.js.map', 404],
    ['GET', '/app/chunk.svg', 404],
    ['GET', '/app/chunk.mjs', 404],
    ['GET', '/app/font.woff2', 404],
    ['GET', '/app/favicon.ico', 404],
    ['GET', '/app/chunk.JS', 404],
    ['POST', '/checkout', 405],
    ['OPTIONS', '/app/checkout', 405],
    ['PUT', '/app/chunk.js', 405],
  ]) {
    const request = new Request(origin + path, { method });
    const existingResponse = new Response(method === 'HEAD' ? null : 'existing marketing body', {
      status,
      headers: { 'X-Marketing': 'existing metadata' },
    });
    const response = await worker.fetch(request, {
      ASKSTAGE_APP: { fetch: () => assert.fail('unexpected app binding access') },
      MARKETING_ASSETS: {
        fetch(marketingRequest) {
          assert.equal(marketingRequest, request);
          return existingResponse;
        },
      },
    });
    assert.equal(response, existingResponse, `${method} ${path}`);
  }
});
