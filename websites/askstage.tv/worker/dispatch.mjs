const checkoutPath = '/app/checkout';
const appAsset = /^\/app\/[A-Za-z0-9_-]+\.(?:js|css)$/;

// Keep the public site's security headers on responses from the app binding.
// Cloudflare applies public/_headers only to marketing asset responses.
const publicHeaders = {
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'strict-origin-when-cross-origin',
  'X-Frame-Options': 'SAMEORIGIN',
  'Permissions-Policy': 'geolocation=(), microphone=(), camera=(), interest-cohort=()',
  'Strict-Transport-Security': 'max-age=31536000',
};

export default {
  async fetch(request, env) {
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return env.MARKETING_ASSETS.fetch(request);
    }

    const url = new URL(request.url);
    if (url.pathname === '/checkout') {
      url.pathname = checkoutPath;
    } else if (url.pathname !== checkoutPath && !appAsset.test(url.pathname)) {
      return env.MARKETING_ASSETS.fetch(request);
    }

    const appRequest = new Request(url, request);
    appRequest.headers.delete('Authorization');
    appRequest.headers.delete('Cookie');
    const response = await env.ASKSTAGE_APP.fetch(appRequest);
    const headers = new Headers(response.headers);
    for (const [name, value] of Object.entries(publicHeaders)) {
      headers.set(name, value);
    }
    if (url.hostname.endsWith('.workers.dev')) {
      headers.set('X-Robots-Tag', 'noindex');
    }
    return new Response(response.body, {
      status: response.status,
      statusText: response.statusText,
      headers,
    });
  },
};
