const documentPaths = new Set([
  '/host',
  '/shows',
  '/shows/new',
  '/checkout',
  '/my',
  '/signed-out',
  '/login',
  '/sign-in-from-email-link',
  '/sso',
  '/sso/callback',
  '/sso/setup',
]);
const showCode = '[2-9bcdfghjkmnpqrstvwxzBCDFGHJKMNPQRSTVWXZ]{6}';
const showDocument = new RegExp(
  `^(?:/${showCode}(?:/edit)?|/host/${showCode})$`,
);
const ssoSettings = /^\/(?:spaces\/[^/]+|space\/[^/]+\/[^/]+)\/settings\/sso$/;
const reservedAppPath = /^\/(?:__|api|v0)(?:\/|$)/i;
const appMediaPolicy = 'geolocation=(), microphone=(self), camera=(self), interest-cohort=()';

function isRootDocument(path) {
  return documentPaths.has(path) || showDocument.test(path) ||
    (!path.includes('%') && ssoSettings.test(path));
}

function appRoute(pathname) {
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
    const route = appRoute(url.pathname);
    if (!route) return env.MARKETING_ASSETS.fetch(request);

    const accept = request.headers.get('Accept');
    const defaultDocumentAccept = route.document && (!accept || accept === '*/*');
    let appRequest = request;
    if (route.pathname !== url.pathname || defaultDocumentAccept) {
      url.pathname = route.pathname;
      appRequest = new Request(url, request);
      if (defaultDocumentAccept) appRequest.headers.set('Accept', 'text/html');
    }

    const response = await env.ASKSTAGE_APP.fetch(appRequest);
    const contentType = response.headers.get('Content-Type')?.split(';', 1)[0].trim().toLowerCase();
    if (!route.document || response.status !== 200 || contentType !== 'text/html') {
      return response;
    }

    const headers = new Headers(response.headers);
    headers.set('Permissions-Policy', appMediaPolicy);
    return new Response(response.body, {
      status: response.status,
      statusText: response.statusText,
      headers,
    });
  },
};
