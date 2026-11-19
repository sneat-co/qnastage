// The app owns its document routes: deploy/askstage-app/worker.mjs is the one
// list (a new app page is added there only). '/' is the landing's home, never
// forwarded.
import {
  pages as appPages,
  showRoute as showDocument,
  ssoRoute as ssoSettings,
} from '../../../deploy/askstage-app/worker.mjs';

// The shows page's canonical URL keeps its trailing slash (founder,
// 2026-11-19: "Rule: canonical is /shows/"), and "/shows, /show and /show/ all
// redirect (308) to /shows/". These convenience redirects are the only ones
// here; every other path is served or is a 404.
const showsPage = '/shows/';
const showsRedirects = new Set(['/shows', '/show', '/show/']);

const documentPaths = new Set([...appPages].filter((path) => path !== '/'));
const reservedAppPath = /^\/(?:__|api|v0)(?:\/|$)/i;
const appMediaPolicy = 'geolocation=(), microphone=(self), camera=(self), interest-cohort=()';

// Keep the public site's security headers on responses from the app binding.
// Cloudflare applies public/_headers only to marketing asset responses.
const publicHeaders = {
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'strict-origin-when-cross-origin',
  'X-Frame-Options': 'SAMEORIGIN',
  'Permissions-Policy': 'geolocation=(), microphone=(), camera=(), interest-cohort=()',
  'Strict-Transport-Security': 'max-age=31536000',
};

function isRootDocument(path) {
  return documentPaths.has(path) || showDocument.test(path) ||
    (!path.includes('%') && ssoSettings.test(path));
}

function appRoute(pathname) {
  // The app serves the canonical /shows/ as its /shows document: the slash is
  // the public URL's, and the app worker of any release knows /app/shows.
  if (pathname === showsPage) pathname = '/shows';
  if (pathname === '/app') return { pathname, document: true };
  if (!pathname.startsWith('/app/')) {
    // The app publisher only handles /app. This rewrite is internal to the
    // binding, so Angular still sees the public root URL in the browser.
    if (isRootDocument(pathname)) return { pathname: '/app' + pathname, document: true };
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
  const document = relative === '/' || isRootDocument(relative.replace(/\/$/, ''));
  if (!document && isRootDocument(decoded.replace(/\/$/, ''))) return;
  return {
    pathname: document && relative !== '/' ? pathname.replace(/\/$/, '') : pathname,
    document,
  };
}

export default {
  async fetch(request, env) {
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return env.MARKETING_ASSETS.fetch(request);
    }

    const url = new URL(request.url);
    if (showsRedirects.has(url.pathname)) {
      // Founder, 2026-11-19: "/shows, /show and /show/ all redirect (308) to
      // /shows/". A convenience redirect, the only one here; the query stays.
      url.pathname = showsPage;
      const headers = new Headers({ ...publicHeaders, Location: url.href });
      if (url.hostname.endsWith('.workers.dev')) headers.set('X-Robots-Tag', 'noindex');
      return new Response(null, { status: 308, headers });
    }
    const route = appRoute(url.pathname);
    if (!route) return env.MARKETING_ASSETS.fetch(request);
    // The routed path, so a trailing slash or the /app prefix cannot skip it.
    const showPage =
      route.document && showDocument.test(route.pathname.replace(/^\/app(?=\/)/, ''));

    const accept = request.headers.get('Accept');
    const defaultDocumentAccept = route.document && (!accept || accept === '*/*');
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
    const contentType = headers.get('Content-Type')?.split(';', 1)[0].trim().toLowerCase();
    if (route.document && response.status === 304) {
      // A revalidation response updates the cached document's headers. Keep
      // the policy selected for its original representation.
      headers.delete('Permissions-Policy');
    } else if (route.document && response.status === 200 && contentType === 'text/html') {
      headers.set('Permissions-Policy', appMediaPolicy);
    }
    // Every show is unlisted today, so per-show pages are noindex for crawlers
    // that never run the app's JavaScript. When a public visibility exists,
    // this becomes the per-show decision (studio packet AP-6/AP-7).
    if (url.hostname.endsWith('.workers.dev') || showPage) {
      headers.set('X-Robots-Tag', 'noindex');
    }
    return new Response(response.body, {
      status: response.status,
      statusText: response.statusText,
      headers,
    });
  },
};
