// ASSETS must use html_handling="none", not_found_handling="none", and
// run_worker_first=true. The deployment/routing activation is a separate gate.
// Mirrors app.routes.ts appRoutes + @sneat/auth-ui 0.27.53 authRoutes (company SSO
// pages are not routed, qnastage#141).
// Keep static names case-sensitive, matching Angular; only show codes fold case.
// The shared route list governs public activation: the askstage.tv landing
// worker (websites/qnastage.tv/worker/dispatch.mjs) imports these exports to
// decide which root paths it forwards to this app, so a new app page is added
// here only. The landing redeploys on every main push that touches this file,
// but this Worker ships with the batched app release: ship a new page in the
// app release BEFORE merging its route here (else askstage.tv/<page> gets this
// Worker's bodyless 404), and drop a removed page here before the release that
// removes it.
export const pages = new Set([
  '/',
  '/signed-out',
  '/my',
  '/show',
  '/shows',
  '/studio',
  '/checkout',
  '/start',
  '/purchases',
  '/admin',
  '/login',
  '/sign-in-from-email-link',
]);
// The provider stores canonical slugs as letters or digits separated by single hyphens.
export const askSegment = '[\\p{L}\\p{Nd}]+(?:-[\\p{L}\\p{Nd}]+)*';
export const askRoute = new RegExp(`^/ask/${askSegment}$`, 'u');
// Public show page /ask/{handle}/{slug} plus dynamic CTA shortcuts /live and /next.
export const askShowRoute = new RegExp(
  `^/ask/${askSegment}/(?![qQ]$)${askSegment}$`,
  'u',
);
export const code = '[2-9bcdfghjkmnpqrstvwxzBCDFGHJKMNPQRSTVWXZ]{6}';
// Studio pages nested under /studio/p/{handle}: page workspace, /new-show,
// /{code} (host room / plan), and /{code}/edit. Clean cut: /show/{code} and
// /studio/show/{code} are gone.
export const studioPageRoute = new RegExp(
  `^/studio/p/${askSegment}(?:/new-show|/${code}(?:/edit)?)?$`,
  'u',
);
// Public question pages: /ask/{handle}/{slug}/q/{questionID} with an optional
// decorative slug. Question IDs are case-sensitive: never fold.
export const questionID = 'q_[0-9A-Za-z]{18}';
export const questionRoute = new RegExp(
  `^/ask/${askSegment}/(?!(?:[lL][iI][vV][eE]|[nN][eE][xX][tT]|[qQ])/)${askSegment}/q/${questionID}(?:/[^/]{1,200})?$`,
  'u',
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
      askShowRoute.test(decoded) ||
      pages.has(decoded) ||
      studioPageRoute.test(decoded) ||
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
