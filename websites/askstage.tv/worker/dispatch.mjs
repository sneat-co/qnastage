// The app owns its document routes: deploy/askstage-app/worker.mjs is the one
// list (a new app page is added there only). '/' is the landing's home, never
// forwarded.
import {
  pages as appPages,
  showRoute as showDocument,
  questionRoute as questionDocument,
  channelRoute as channelDocument,
  ssoRoute as ssoSettings,
} from '../../../deploy/askstage-app/worker.mjs';
import { readPublic, rewriteHead } from './head.mjs';

const documentPaths = new Set([...appPages].filter((path) => path !== '/'));
const reservedAppPath = /^\/(?:__|api|v0)(?:\/|$)/i;
const appMediaPolicy =
  'geolocation=(), microphone=(self), camera=(self), interest-cohort=()';

// Keep the public site's security headers on responses from the app binding.
// Cloudflare applies public/_headers only to marketing asset responses.
const publicHeaders = {
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'strict-origin-when-cross-origin',
  'X-Frame-Options': 'SAMEORIGIN',
  'Permissions-Policy':
    'geolocation=(), microphone=(), camera=(), interest-cohort=()',
  'Strict-Transport-Security': 'max-age=31536000',
};

function isRootDocument(path) {
  return (
    documentPaths.has(path) ||
    showDocument.test(path) ||
    questionDocument.test(path) ||
    channelDocument.test(path) ||
    (!path.includes('%') && ssoSettings.test(path))
  );
}

function appRoute(pathname) {
  // /show/ is the convenience redirect's address too; the app serves it as /show.
  if (pathname === '/show/') pathname = '/show';
  if (pathname === '/app') return { pathname, document: true };
  if (!pathname.startsWith('/app/')) {
    // The app publisher only handles /app. This rewrite is internal to the
    // binding, so Angular still sees the public root URL in the browser.
    if (isRootDocument(pathname))
      return { pathname: '/app' + pathname, document: true };
    return;
  }

  const relative = pathname.slice('/app'.length);
  if (relative.includes('//') || /%(?:2f|5c|2e|00)/i.test(relative)) return;
  let decoded;
  try {
    decoded = decodeURIComponent(relative);
  } catch {
    return;
  }
  if (reservedAppPath.test(decoded) || /\.html$/i.test(decoded)) return;

  // The app publisher owns the asset manifest in this namespace. Exact
  // document recognition here controls media headers and content negotiation.
  const document =
    relative === '/' || isRootDocument(relative.replace(/\/$/, ''));
  if (!document && isRootDocument(decoded.replace(/\/$/, ''))) return;
  return {
    pathname:
      document && relative !== '/' ? pathname.replace(/\/$/, '') : pathname,
    document,
  };
}

export default {
  async fetch(request, env) {
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return env.MARKETING_ASSETS.fetch(request);
    }

    const url = new URL(request.url);
    const route = appRoute(url.pathname);
    if (!route) return env.MARKETING_ASSETS.fetch(request);
    // The routed path, so a trailing slash or the /app prefix cannot skip it.
    const routed = route.pathname.replace(/^\/app(?=\/)/, '');
    const showPage =
      route.document &&
      (showDocument.test(routed) || questionDocument.test(routed));

    const accept = request.headers.get('Accept');
    const defaultDocumentAccept =
      route.document && (!accept || accept === '*/*');
    url.pathname = route.pathname;
    const appRequest = new Request(url, request);
    appRequest.headers.delete('Authorization');
    appRequest.headers.delete('Cookie');
    if (defaultDocumentAccept) appRequest.headers.set('Accept', 'text/html');

    const response = await env.ASKSTAGE_APP.fetch(appRequest);
    const headers = new Headers(response.headers);
    for (const [name, value] of Object.entries(publicHeaders)) {
      headers.set(name, value);
    }
    const contentType = headers
      .get('Content-Type')
      ?.split(';', 1)[0]
      .trim()
      .toLowerCase();
    if (route.document && response.status === 304) {
      // A revalidation response updates the cached document's headers. Keep
      // the policy selected for its original representation.
      headers.delete('Permissions-Policy');
    } else if (
      route.document &&
      response.status === 200 &&
      contentType === 'text/html'
    ) {
      headers.set('Permissions-Policy', appMediaPolicy);
    }
    // Per-show pages are noindex for crawlers that never run the app's
    // JavaScript unless the show is public (AP-6d): then the head is
    // rendered here from the public read (head.mjs) and the page is
    // indexable. /show/{code}/edit, /host and /follow-up stay noindex, and so
    // does any page whose read fails.
    let meta;
    const html = response.status === 200 && contentType === 'text/html';
    // A revalidation (304) needs the same robots header as the document it
    // revalidates, so it reads too; only a full document is rewritten.
    if (
      showPage &&
      request.method === 'GET' &&
      (html || response.status === 304)
    ) {
      meta = await readPublic(env.ASKSTAGE_API_ORIGIN, routed);
    }
    if (
      url.hostname.endsWith('.workers.dev') ||
      (showPage && !meta?.indexable)
    ) {
      headers.set('X-Robots-Tag', 'noindex');
    }
    const out = new Response(response.body, {
      status: response.status,
      statusText: response.statusText,
      headers,
    });
    if (meta && html) {
      // The rewritten body has another length and validator.
      out.headers.delete('Content-Length');
      out.headers.delete('ETag');
      return rewriteHead(out, meta);
    }
    return out;
  },
};
