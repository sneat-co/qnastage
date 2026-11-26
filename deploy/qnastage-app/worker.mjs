// ASSETS must use html_handling="none", not_found_handling="none", and
// run_worker_first=true. The deployment/routing activation is a separate gate.
// Mirrors app.routes.ts appRoutes + @sneat/auth-ui 0.27.53 authRoutes (company SSO
// pages are not routed, qnastage#141).
// Keep static names case-sensitive, matching Angular; only show codes fold case.
// The shared route list governs public activation: the qnastage.tv landing
// worker (websites/qnastage.tv/worker/dispatch.mjs) imports these exports to
// decide which root paths it forwards to this app, so a new app page is added
// here only. The landing redeploys on every main push that touches this file,
// but this Worker ships with the batched app release: ship a new page in the
// app release BEFORE merging its route here (else qnastage.tv/<page> gets this
// Worker's bodyless 404), and drop a removed page here before the release that
// removes it.
export const pages = new Set([
  '/',
  '/signed-out',
  '/my',
  '/show',
  '/shows',
  '/studio',
  '/studio/show/new',
  '/checkout',
  '/start',
  '/purchases',
  '/admin',
  '/login',
  '/sign-in-from-email-link',
]);
// The provider stores canonical slugs as letters or digits separated by single hyphens.
// The landing enables this route separately after the app release.
export const askRoute = /^\/ask\/[\p{L}\p{Nd}]+(?:-[\p{L}\p{Nd}]+)*$/u;
export const code = '[2-9bcdfghjkmnpqrstvwxzBCDFGHJKMNPQRSTVWXZ]{6}';
// Every page with a code lives under a prefix (founder, 2026-11-19): the show
// page /show/{code} (the follow-up room is embedded in it) and Studio's
// /studio/show/{code} and /studio/show/{code}/edit. A bare /{code}, /host,
// /host/{code}, /show/{code}/edit and /follow-up/{code} are not forwarded: no
// redirects, clean cut.
export const showRoute = new RegExp(
  `^/(?:show/${code}|studio/show/${code}(?:/edit)?)$`,
);
// Public question pages (A11, AP-7): /show/{code}/q/{questionID} with an
// optional slug: any one segment, ignored by the app (a stale or edited slug
// still opens the page, with the canonical link). Question IDs are
// case-sensitive: never fold.
export const questionID = 'q_[0-9A-Za-z]{18}';
export const questionRoute = new RegExp(
  `^/show/${code}/q/${questionID}(?:/[^/]{1,200})?$`,
);
// The channel link (A10, R6c): /youtube/@{handle} dispatches in the app to
// /show/{code} or /youtube/@{handle}/profile. The handle is what the app's
// matcher accepts (public-routing.ts HANDLE_PATTERN): "@" and at least one
// more character, no "/", "@", ";" or white space, so the app never boots on
// an address it cannot match.
export const channelRoute = /^\/youtube\/@[^/@\s;]+(?:\/profile)?$/;
export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    const path = url.pathname;
    if (path !== '/app' && !path.startsWith('/app/')) {
      return new Response(null, { status: 404 });
    }
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return new Response(null, {
        status: 405,
        headers: { Allow: 'GET, HEAD' },
      });
    }
    if (path === '/app') {
      url.pathname = '/app/';
      return Response.redirect(url, 308);
    }
    // Encoded separators/dots must not become a different route in ASSETS.
    // Auth pages such as /app/login remain ordinary Angular navigation; API
    // and Firebase handler namespaces are never application fallbacks.
    const relative = path.slice('/app'.length);
    let decoded;
    try {
      decoded = decodeURIComponent(relative);
    } catch {
      return new Response(null, { status: 404 });
    }
    if (
      /%(?:2f|5c|2e|00)/i.test(relative) ||
      relative.includes('\\') ||
      relative.includes('\0') ||
      /^\/(?:__|v0|api)(?:\/|$)/.test(decoded)
    ) {
      return new Response(null, { status: 404 });
    }
    url.pathname = relative === '/' ? '/index.html' : relative;
    let response = await env.ASSETS.fetch(new Request(url, request));
    const navigation = request.headers
      .get('Accept')
      ?.split(',')
      .some(
        (part) =>
          /^text\/html(?:\s*;|\s*$)/i.test(part.trim()) &&
          !/;\s*q=0(?:\.0*)?(?:\s*;|\s*$)/i.test(part),
      );
    const registered =
      askRoute.test(decoded) ||
      pages.has(decoded) ||
      showRoute.test(decoded) ||
      questionRoute.test(decoded) ||
      channelRoute.test(decoded);
    if (response.status === 404 && navigation && registered) {
      url.pathname = '/index.html';
      response = await env.ASSETS.fetch(new Request(url, request));
    }
    if (
      decoded === '/admin' ||
      (decoded === '/purchases' && url.searchParams.has('packOffer'))
    ) {
      const headers = new Headers(response.headers);
      headers.set('X-Robots-Tag', 'noindex');
      headers.set('Referrer-Policy', 'no-referrer');
      response = new Response(response.body, {
        status: response.status,
        headers,
      });
    }
    return request.method === 'HEAD' ? new Response(null, response) : response;
  },
};
