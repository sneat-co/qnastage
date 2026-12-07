const CANONICAL_ORIGIN = 'https://askstage.tv';

export default {
  async fetch(request) {
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return new Response('Method Not Allowed', { status: 405 });
    }
    const url = new URL(request.url);
    // Defensive domain redirect: preserve path and query or send root to canonical apex.
    const target = new URL(url.pathname + url.search, CANONICAL_ORIGIN);
    return new Response(null, {
      status: 301,
      headers: {
        Location: target.href,
        'Cache-Control': 'public, max-age=3600',
        'X-Robots-Tag': 'noindex',
      },
    });
  },
};
