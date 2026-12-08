// Edge-rendered head for public show and question pages (studio packet
// qnastage#128, architecture §12; A11, AP-7). The app renders in the browser
// only, so crawlers and link-preview bots that do not run JavaScript see
// index.html's defaults; this module fetches the one public read endpoint and
// rewrites the head with HTMLRewriter. The SPA still boots on top and applies
// the same rules (show-meta.ts). Any failure leaves the document as it is,
// noindex.

export const SITE = 'https://askstage.tv';
export const SUFFIX = ' · AskStage.TV';
export const DESCRIPTION_MAX = 160;
export const FETCH_TIMEOUT_MS = 1500;

const askSeg = '([\\p{L}\\p{Nd}]+(?:-[\\p{L}\\p{Nd}]+)*)';
const askShowPath = new RegExp(`^/ask/${askSeg}/${askSeg}$`, 'u');
const askQuestionPath = new RegExp(
  `^/ask/${askSeg}/${askSeg}/q/(q_[0-9A-Za-z]{18})(?:/[^/]{1,200})?$`,
  'u',
);
const dynamicShowTargets = new Set(['live', 'next', 'q']);
const videoID = /^[A-Za-z0-9_-]{11}$/;

/**
 * The public read a page's head needs, or undefined for any other path.
 * Dynamic CTA shortcuts (/live, /next) stay noindex without pre-fetching a fixed slug.
 */
export function publicReadPath(path) {
  if (/%(?:2f|5c|00)/i.test(path)) return undefined;
  let decoded;
  try {
    decoded = decodeURIComponent(path);
  } catch {
    return undefined;
  }
  const q = askQuestionPath.exec(decoded);
  if (q) {
    const handle = q[1].toLowerCase();
    const slug = q[2].toLowerCase();
    if (dynamicShowTargets.has(slug)) return undefined;
    return `/v0/qnastage/ask/${encodeURIComponent(handle)}/${encodeURIComponent(slug)}/q/${q[3]}`;
  }
  const s = askShowPath.exec(decoded);
  if (s) {
    const handle = s[1].toLowerCase();
    const slug = s[2].toLowerCase();
    if (dynamicShowTargets.has(slug)) return undefined;
    return `/v0/qnastage/ask/${encodeURIComponent(handle)}/${encodeURIComponent(slug)}`;
  }
  return undefined;
}

function clip(text, max) {
  const one = String(text ?? '')
    .replace(/\s+/g, ' ')
    .trim();
  const chars = Array.from(one);
  return chars.length <= max
    ? one
    : chars
        .slice(0, max - 1)
        .join('')
        .trimEnd() + '…';
}

export function escapeHtml(s) {
  return String(s).replace(
    /[&<>"']/g,
    (c) =>
      ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[
        c
      ],
  );
}

/**
 * The head of a page from its public_page answer: title, description, the
 * canonical URL when indexable, an optional noscript block and JSON-LD.
 * A show page is indexable when the show is public and past planning (the
 * endpoint never answers planning); a question page answers only for a
 * public show, so an answer is indexable.
 */
export function pageMeta(answer) {
  const show = answer?.show;
  if (!show || typeof show.code !== 'string') return undefined;
  const handle = show.askHandle || answer?.handle;
  const slug = show.slug;
  const showUrl =
    handle && slug
      ? `${SITE}/ask/${encodeURIComponent(handle)}/${encodeURIComponent(slug)}`
      : `${SITE}/shows/`;
  const name = clip(show.title, 100) || 'Live AMA video show';
  const q = answer.question;
  if (q) {
    const text = clip(q.text, 300);
    const lead = q.number ? `Q${q.number}: ` : '';
    const meta = {
      title: clip(lead + text, 70) + SUFFIX,
      description: clip(
        `${text} Asked on “${name}”, a live AMA on AskStage.TV.`,
        DESCRIPTION_MAX,
      ),
      url: SITE + q.path,
      indexable: show.visibility === 'public',
      noscript:
        `<main><h1>${escapeHtml(text)}</h1>` +
        `<p>Asked on <a href="${escapeHtml(showUrl)}">${escapeHtml(name)}</a>.</p></main>`,
    };
    if (q.clip?.platform === 'youtube' && videoID.test(q.clip.videoID ?? '')) {
      const ld = {
        '@context': 'https://schema.org',
        '@type': 'VideoObject',
        name: clip(text, 100),
        description: meta.description,
        thumbnailUrl: `https://i.ytimg.com/vi/${q.clip.videoID}/hqdefault.jpg`,
        uploadDate: q.presentedAt,
        embedUrl: `https://www.youtube-nocookie.com/embed/${q.clip.videoID}?start=${q.clip.start}${q.clip.end ? `&end=${q.clip.end}` : ''}`,
      };
      // "<" never ends the script: JSON-LD is data, not markup.
      meta.jsonLD = JSON.stringify(ld).replace(/</g, '\\u003c');
    }
    return meta;
  }
  const lead =
    show.state === 'cancelled'
      ? 'Cancelled. '
      : show.state === 'live'
        ? 'Live now. '
        : '';
  const about = show.description?.trim()
    ? show.description
    : `Ask and upvote questions for “${name}”, a live Ask Me Anything (AMA) video show on AskStage.TV.`;
  return {
    title: name + SUFFIX,
    description: clip(lead + about, DESCRIPTION_MAX),
    url: showUrl,
    indexable:
      Boolean(handle && slug) &&
      show.visibility === 'public' &&
      show.state !== 'planning',
  };
}

const askPath = /^\/ask\/([\p{L}\p{Nd}]+(?:-[\p{L}\p{Nd}]+)*)$/u;
const ASK_IMAGE = `${SITE}/assets/og.jpg`;

/** The handle of an /ask/{handle} path (percent-decoded), or undefined. */
export function askHandle(path) {
  if (/%(?:2f|5c|00)/i.test(path)) return undefined;
  try {
    return askPath.exec(decodeURIComponent(path))?.[1];
  } catch {
    return undefined;
  }
}

/**
 * The head of a public creator Ask page. The public Ask read answers only
 * the handle, the consent version and the published questions: there is no
 * display name, avatar or bio to use, so the page is named by its @handle.
 * The Ask page has no upvotes and holds questions for review, so the
 * description says only that. The Ask crumb of the breadcrumb is left out:
 * there is no /ask/ page to link it to.
 */
export function askMeta(handle) {
  const who = '@' + clip(handle, 40);
  const title = clip(`Ask ${who} — live Q&A on AskStage.TV`, 70);
  const description = clip(
    `Ask ${who} a question on AskStage.TV. Questions are reviewed first, and approved ones are published on the page.`,
    DESCRIPTION_MAX,
  );
  const url = `${SITE}/ask/${encodeURIComponent(handle)}`;
  const ld = [
    {
      '@context': 'https://schema.org',
      '@type': 'ProfilePage',
      url,
      mainEntity: { '@type': 'Person', name: who, url },
    },
    {
      '@context': 'https://schema.org',
      '@type': 'BreadcrumbList',
      itemListElement: [
        {
          '@type': 'ListItem',
          position: 1,
          name: 'AskStage.TV',
          item: `${SITE}/`,
        },
        { '@type': 'ListItem', position: 2, name: `Ask ${who}`, item: url },
      ],
    },
  ];
  return {
    title,
    description,
    url,
    image: ASK_IMAGE,
    twitter: true,
    indexable: true,
    // "<" never ends the script: JSON-LD is data, not markup.
    jsonLD: JSON.stringify(ld).replace(/</g, '\\u003c'),
  };
}

// A public_page 404 (no such show, a question not aired yet, or a backend
// without public_page) is kept this long in this Worker's own cache (batch
// review m3, qnastage#133): one origin read per page per 30 s, not one per
// load. The API is another Cloudflare zone, which honours its own no-store
// on a miss, so a `cf` TTL on the subrequest would not keep it. A newly
// aired question gets its edge head within 30 s; the app renders it meanwhile.
export const MISS_TTL_S = 30;
const MISS_KEY = `${SITE}/__edge/public-page-miss`;

/** Reads a page's public answer; undefined on any failure (the page stays as it is). */
export async function readPublic(
  apiOrigin,
  path,
  fetchImpl = fetch,
  cache = globalThis.caches?.default,
) {
  const read = publicReadPath(path);
  if (!apiOrigin || !read) return undefined;
  const key = cache ? new Request(MISS_KEY + read) : undefined;
  try {
    if (key && (await cache.match(key))) return undefined;
  } catch {
    // A cache that fails is no cache: read the answer.
  }
  try {
    const response = await fetchImpl(apiOrigin.replace(/\/$/, '') + read, {
      headers: { Accept: 'application/json' },
      signal: AbortSignal.timeout(FETCH_TIMEOUT_MS),
      // The answer is public (60 s at Cloudflare, publicText): a burst of
      // hits on one page costs one read.
      cf: {
        cacheTtlByStatus: { '200-299': 60, '300-599': 0 },
        cacheEverything: true,
      },
    });
    if (response.status === 404 && key) {
      try {
        await cache.put(
          key,
          new Response('', {
            headers: { 'Cache-Control': `max-age=${MISS_TTL_S}` },
          }),
        );
      } catch {
        // Not kept: the next load reads again.
      }
    }
    if (response.status !== 200) return undefined;
    return pageMeta(await response.json());
  } catch {
    return undefined;
  }
}

/**
 * Reads an Ask page's public answer. {meta} for a claimed, published handle;
 * {missing: true} when the API answers ask_page_not_found (kept 30 s like a missing
 * show page); undefined on any other failure, so the page is served as it is,
 * noindex.
 */
export async function readAsk(
  apiOrigin,
  path,
  fetchImpl = fetch,
  cache = globalThis.caches?.default,
) {
  const handle = askHandle(path);
  if (!apiOrigin || !handle) return undefined;
  const read = `/v0/qnastage/ask/${encodeURIComponent(handle)}`;
  const key = cache ? new Request(MISS_KEY + read) : undefined;
  try {
    if (key && (await cache.match(key))) return { missing: true };
  } catch {
    // A cache that fails is no cache: read the answer.
  }
  try {
    const response = await fetchImpl(apiOrigin.replace(/\/$/, '') + read, {
      headers: { Accept: 'application/json' },
      signal: AbortSignal.timeout(FETCH_TIMEOUT_MS),
      cf: {
        cacheTtlByStatus: { '200-299': 60, '300-599': 0 },
        cacheEverything: true,
      },
    });
    // Only the API's own "no such page" is an unclaimed handle. Any other 404
    // (a route not registered during a rollout, a proxy page) is a failure,
    // so a claimed handle is never served or cached as missing.
    if (
      response.status === 404 &&
      (await response.json().catch(() => undefined))?.error?.code ===
        'ask_page_not_found'
    ) {
      if (key) {
        try {
          await cache.put(
            key,
            new Response('', {
              headers: { 'Cache-Control': `max-age=${MISS_TTL_S}` },
            }),
          );
        } catch {
          // Not kept: the next load reads again.
        }
      }
      return { missing: true };
    }
    if (response.status !== 200) return undefined;
    const answer = await response.json();
    if (
      typeof answer?.handle !== 'string' ||
      !askHandle('/ask/' + answer.handle)
    )
      return undefined;
    return { meta: askMeta(answer.handle) };
  } catch {
    return undefined;
  }
}

/** Rewrites the document's head (and a noscript block) with meta. */
export function rewriteHead(
  response,
  meta,
  Rewriter = globalThis.HTMLRewriter,
) {
  const content = (value) => ({
    element: (el) => el.setAttribute('content', value),
  });
  let extra = `<meta property="og:url" content="${escapeHtml(meta.url)}" />`;
  if (meta.indexable)
    extra += `<link rel="canonical" href="${escapeHtml(meta.url)}" />`;
  else extra += '<meta name="robots" content="noindex" />';
  if (meta.twitter)
    extra +=
      `<meta name="twitter:title" content="${escapeHtml(meta.title)}" />` +
      `<meta name="twitter:description" content="${escapeHtml(meta.description)}" />`;
  if (meta.jsonLD)
    extra += `<script type="application/ld+json">${meta.jsonLD}</script>`;
  let rewriter = new Rewriter()
    .on('title', { element: (el) => el.setInnerContent(meta.title) })
    .on('meta[name="description"]', content(meta.description))
    .on('meta[property="og:title"]', content(meta.title))
    .on('meta[property="og:description"]', content(meta.description))
    .on('head', { element: (el) => el.append(extra, { html: true }) });
  if (meta.image)
    rewriter = rewriter.on('meta[property="og:image"]', content(meta.image));
  if (meta.noscript) {
    rewriter = rewriter.on('body', {
      element: (el) =>
        el.prepend(`<noscript>${meta.noscript}</noscript>`, { html: true }),
    });
  }
  return rewriter.transform(response);
}
