// The app owns its document routes: deploy/qnastage-app/worker.mjs is the one
// list (a new app page is added there only). '/' is the landing's home, never
// forwarded.
import {
  pages as appPages,
  askRoute,
  askShowRoute,
  studioPageRoute,
  questionRoute as questionDocument,
  channelRoute as channelDocument,
} from '../../../deploy/qnastage-app/worker.mjs';
import { readAsk, readPublic, rewriteHead } from './head.mjs';

// The shows page's canonical URL keeps its trailing slash (founder,
// 2026-11-19: "Rule: canonical is /shows/"), and "/shows, /show and /show/ all
// redirect (308) to /shows/". These convenience redirects are the only ones
// here; every other path is served or is a 404.
const showsPage = '/shows/';
const showsRedirects = new Set(['/shows', '/show', '/show/']);
const canonicalHost = 'askstage.tv';
const legacyHosts = new Set([
  'qnastage.tv',
  'www.qnastage.tv',
  'www.askstage.tv',
]);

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

function matchDecoded(re, path) {
  if (/%(?:2f|5c|00)/i.test(path)) return false;
  try {
    return re.test(decodeURIComponent(path));
  } catch {
    return false;
  }
}

export function isAskDocument(path) {
  return matchDecoded(askRoute, path);
}

function isAskShowDocument(path) {
  return matchDecoded(askShowRoute, path);
}

function isQuestionDocument(path) {
  return matchDecoded(questionDocument, path);
}

function isStudioPageDocument(path) {
  return matchDecoded(studioPageRoute, path);
}

function isRootDocument(path) {
  return (
    documentPaths.has(path) ||
    isAskDocument(path) ||
    isAskShowDocument(path) ||
    isStudioPageDocument(path) ||
    isQuestionDocument(path) ||
    channelDocument.test(path)
  );
}

function appRoute(pathname) {
  // The app serves the canonical /shows/ as its /shows document: the slash is
  // the public URL's, and the app worker of any release knows /app/shows.
  if (pathname === showsPage) pathname = '/shows';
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
    if (legacyHosts.has(url.hostname.toLowerCase())) {
      // Defensive/contingency domains redirect permanently to askstage.tv
      // preserving path and query; canonical askstage.tv, *.workers.dev, and
      // localhost never redirect (zero loops).
      const target = new URL(url.href);
      target.protocol = 'https:';
      target.hostname = canonicalHost;
      target.port = '';
      return new Response(null, {
        status: 301,
        headers: { ...publicHeaders, Location: target.href },
      });
    }
    if (showsRedirects.has(url.pathname)) {
      // Founder, 2026-11-19: "/shows, /show and /show/ all redirect (308) to
      // /shows/". A convenience redirect, the only one here; the query stays.
      url.pathname = showsPage;
      const headers = new Headers({ ...publicHeaders, Location: url.href });
      if (url.hostname.endsWith('.workers.dev'))
        headers.set('X-Robots-Tag', 'noindex');
      return new Response(null, { status: 308, headers });
    }
    if (
      url.pathname.endsWith('/') &&
      !/%2f/i.test(url.pathname) &&
      isAskDocument(url.pathname.slice(0, -1))
    ) {
      // /ask/{handle}/ is not a page of its own: one canonical form, with
      // no slash (a permanent redirect; the query stays).
      url.pathname = url.pathname.slice(0, -1);
      const headers = new Headers({ ...publicHeaders, Location: url.href });
      if (url.hostname.endsWith('.workers.dev'))
        headers.set('X-Robots-Tag', 'noindex');
      return new Response(null, { status: 301, headers });
    }
    const route = appRoute(url.pathname);
    if (!route) return env.MARKETING_ASSETS.fetch(request);
    // The routed path, so a trailing slash or the /app prefix cannot skip it.
    const routed = route.pathname.replace(/^\/app(?=\/)/, '');
    const askShowPage = route.document && isAskShowDocument(routed);
    const questionPage = route.document && isQuestionDocument(routed);
    const studioPage =
      route.document && (routed === '/studio' || isStudioPageDocument(routed));
    const showPage = askShowPage || questionPage || studioPage;
    // The pages whose head is rendered here (head.mjs): public show and
    // question pages under /ask/{handle}/{slug}, never Studio's.
    const headPage = askShowPage || questionPage;
    // A creator's Ask page (/ask/{handle}): its head is rendered here from
    // the public Ask read, and a handle nobody has claimed is a real 404.
    const askPage = route.document && isAskDocument(routed);
    // The channel link and profile list no shows yet (MVP): not for search.
    const channelPage = route.document && channelDocument.test(routed);

    const accept = request.headers.get('Accept');
    const defaultDocumentAccept =
      route.document && (!accept || accept === '*/*');
    url.pathname = route.pathname;
    const appRequest = new Request(url, request);
    appRequest.headers.delete('Authorization');
    appRequest.headers.delete('Cookie');
    if (defaultDocumentAccept) appRequest.headers.set('Accept', 'text/html');
    if (headPage || askPage) {
      // A per-show or per-handle document's head depends on the show or the
      // handle, not on index.html, so the app's validator does not stand for
      // it: never revalidate.
      appRequest.headers.delete('If-None-Match');
      appRequest.headers.delete('If-Modified-Since');
    }

    const response = await env.QNASTAGE_APP.fetch(appRequest);
    const headers = new Headers(response.headers);
    for (const [name, value] of Object.entries(publicHeaders)) {
      headers.set(name, value);
    }
    if (
      routed === '/admin' ||
      (routed === '/purchases' && url.searchParams.has('packOffer'))
    ) {
      headers.set('X-Robots-Tag', 'noindex');
      headers.set('Referrer-Policy', 'no-referrer');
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
    // indexable. Studio pages stay noindex, and so does any page whose read
    // fails. HEAD reads too, for the same robots header; only a GET's
    // document is rewritten.
    let meta;
    const html = response.status === 200 && contentType === 'text/html';
    const preview = url.hostname.endsWith('.workers.dev');
    if (headPage && html) {
      meta = await readPublic(env.QNASTAGE_API_ORIGIN, routed);
      // A preview host is never indexed: no canonical link beside noindex.
      if (meta && preview) meta = { ...meta, indexable: false };
    }
    let missing = false;
    if (askPage && html) {
      // HEAD reads too, for the same status and robots header.
      const ask = await readAsk(env.QNASTAGE_API_ORIGIN, routed);
      missing = !!ask?.missing;
      meta = ask?.meta;
      if (meta && preview) meta = { ...meta, indexable: false };
    }
    if (preview || channelPage || ((showPage || askPage) && !meta?.indexable)) {
      headers.set('X-Robots-Tag', 'noindex');
    }
    const out = new Response(response.body, {
      // An Ask page nobody has claimed answers 404 with the app's document,
      // which shows its unavailable state.
      status: missing ? 404 : response.status,
      statusText: missing ? 'Not Found' : response.statusText,
      headers,
    });
    if (meta) {
      // The rewritten body has another length and validator, so neither GET
      // nor HEAD advertises index.html's.
      out.headers.delete('Content-Length');
      out.headers.delete('ETag');
      if (request.method === 'GET') return rewriteHead(out, meta);
    }
    return out;
  },
};
