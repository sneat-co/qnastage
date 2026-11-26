// Build: copy public/ to dist/, then expand <!--@include name--> (partials/name.html)
// and the price table and references (prices.json) at build time. No dependencies.
// <!--@include analytics--> is Google Analytics: it expands to nothing while
// analytics.json has an empty ga4MeasurementId.
// Every English page is also written in each locale of i18n.mjs (dist/<locale>/...),
// translated from i18n/<locale>/*.json; a missing or stale translation fails the build.
// `node build.mjs todo` adds missing keys (empty) to the tables and drops unused ones.
import { execFileSync } from 'node:child_process';
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { pages as appPages } from '../../deploy/qnastage-app/worker.mjs';
import { isAskDocument } from './worker/dispatch.mjs';
import { LOCALES, SITE, jsKeys, keysOf, loadTable, pageFile, plain, translateHtml, translateLd } from './i18n.mjs';

process.chdir(path.dirname(fileURLToPath(import.meta.url))); // run from any directory
const TODO = process.argv[2] === 'todo';
// `node build.mjs check <locale>`: translate that locale only and report, writing nothing
// (for translators). QNASTAGE_I18N_DIR points the build at another copy of i18n/.
const CHECK = process.argv[2] === 'check' ? process.argv[3] : null;
const I18N = process.env.QNASTAGE_I18N_DIR || 'i18n';

const read = (f) => fs.readFileSync(f, 'utf8');
const bands = JSON.parse(read('prices.json'));
// The website previews the same frozen amounts the backend verifies.
const studioOffers = JSON.parse(read('../../backend/showpurchase/studio-pricing-v1.json'));
// GA4 measurement ID: one place, analytics.json. Empty = no gtag script, no banner.
const gaId = JSON.parse(read('analytics.json')).ga4MeasurementId || '';
if (gaId && !/^G-[A-Z0-9]+$/.test(gaId)) throw new Error(`analytics.json: bad ga4MeasurementId ${gaId}`);
const showPrices = (b) => [b.single, b.single - 4, b.single - 8, b.weeklyTotal / 4, b.yearlyTotal / 12];
const llmsBands = bands.map((b) => {
  const [single, pack5, pack10, weekly, monthly] = showPrices(b);
  return `${b.label.replace(/–/g, '-')}: €${single} one show, €${pack5 * 5} 5-pack total (€${pack5}/show), €${pack10 * 10} 10-pack total (€${pack10}/show), €${weekly}/show weekly host (€${b.weeklyTotal} every 4 weeks), €${monthly}/show monthly host (€${b.yearlyTotal} once a year)`;
}).join('; ');
const euro = (loc) => new Intl.NumberFormat(loc.lang, {
  style: 'currency', currency: 'EUR', minimumFractionDigits: 0, maximumFractionDigits: 2,
});

const priceTable = (loc, t) => {
  const num = new Intl.NumberFormat(loc.lang, { useGrouping: 'always' }); // es would write 1000 but 10.000
  const eur = euro(loc);
  const choosePlan = t('Choose plan');
  const rows = bands.map((b, tier) => {
    const label = b.label.replace(/\d[\d,]*/g, (n) => num.format(Number(n.replace(/,/g, '')))).replace(/^Up to/, t('Up to'));
    const [singleNum, pack5Num, pack10Num, weeklyNum, monthlyNum] = showPrices(b);
    const single = eur.format(singleNum);
    const pack5 = eur.format(pack5Num);
    const pack5Total = t('{total} total').replace('{total}', eur.format(pack5Num * 5));
    const pack10 = eur.format(pack10Num);
    const pack10Total = t('{total} total').replace('{total}', eur.format(pack10Num * 10));
    const weekly = eur.format(weeklyNum);
    const weeklyTotal = t('{total} / 4 wks').replace('{total}', eur.format(b.weeklyTotal));
    const monthly = eur.format(monthlyNum);
    const yearlyTotal = t('{total} / yr').replace('{total}', eur.format(b.yearlyTotal));
    const allowance = t('{minutes} person-minutes').replace('{minutes}', num.format(b.roomPersonMinutes));
    const choose = `<a class="price-choice" href="/checkout?tier=${tier}&amp;plan=pack5" aria-label="${choosePlan} · ${label}">${choosePlan}</a>`;
    const perShowSuffix = `<span class="price-unit">${t('/show')}</span>`;
    const cell = (plan, planName, price, sub = '', withUnit = false) =>
      `<a class="price-link" href="/checkout?tier=${tier}&amp;plan=${plan}" aria-label="${planName} · ${label} · ${price}${withUnit ? t('/show') : ''}${sub ? ' · ' + sub : ''}">${price}${withUnit ? perShowSuffix : ''}${sub ? `<small class="price-sub">${sub}</small>` : ''}</a>`;
    return `<tr><th scope="row">${label.replace('–', '–<wbr>')}<small class="price-allowance">${allowance}</small>${choose}</th><td>${cell('pack1', t('One show'), single)}</td><td>${cell('pack5', t('5-pack'), pack5, pack5Total, true)}</td><td>${cell('pack10', t('10-pack'), pack10, pack10Total, true)}</td><td>${cell('weekly', t('Weekly host'), weekly, weeklyTotal, true)}</td><td class="price-recommended">${cell('monthly', t('Monthly host'), monthly, yearlyTotal, true)}</td></tr>`;
  }).join('');
  return `<table class="price-comparison" aria-labelledby="prices-per-show">
<thead><tr>
<th scope="col" class="price-plan-heading">${t('Subscribers or followers')}<small id="prices-per-show">${t('Per show · VAT included')}</small></th>
<th scope="col" class="price-plan-heading"><span class="price-plan-name">${t('One show')}</span><small>${t('Pay once, no subscription')}</small></th>
<th scope="col" class="price-plan-heading"><span class="price-plan-name">${t('5-pack')}</span><small>${t('5 shows, pay once')}</small></th>
<th scope="col" class="price-plan-heading"><span class="price-plan-name">${t('10-pack')}</span><small>${t('10 shows, pay once')}</small></th>
<th scope="col" class="price-plan-heading"><span class="price-plan-name">${t('Weekly host')}</span><small>${t('4 shows every 4 weeks')}</small></th>
<th scope="col" class="price-plan-heading price-recommended"><span class="price-recommendation">${t('Recommended')}</span><span class="price-plan-name">${t('Monthly host')}</span><small>${t('12 shows a year')}</small></th>
</tr></thead>
<tbody>${rows}</tbody></table>`;
};
const compactPriceTable = (loc, t) => {
  const num = new Intl.NumberFormat(loc.lang, { useGrouping: 'always' });
  const eur = euro(loc);
  const selectLabel = t('Select');
  const fromLabel = t('from');
  const perShow = t('/show');
  const rows = bands.map((b, tier) => {
    const label = b.label.replace(/\d[\d,]*/g, (n) => num.format(Number(n.replace(/,/g, '')))).replace(/^Up to/, t('Up to'));
    const monthly = eur.format(b.yearlyTotal / 12);
    const allowance = t('{minutes} person-minutes').replace('{minutes}', num.format(b.roomPersonMinutes));
    return `<tr><th scope="row">${label.replace('–', '–<wbr>')}<small class="price-allowance">${allowance}</small></th><td class="price-compact-price"><span class="price-from">${fromLabel}</span> <strong>${monthly}</strong><span class="price-unit">${perShow}</span></td><td class="price-compact-action"><a class="button price-row-btn" href="/checkout?tier=${tier}" aria-label="${selectLabel} · ${label} · ${fromLabel} ${monthly}${perShow}">${selectLabel}</a></td></tr>`;
  }).join('');
  return `<table class="price-comparison price-compact" aria-labelledby="prices-compact-sub">
<thead><tr>
<th scope="col">${t('Subscribers or followers')}<small id="prices-compact-sub">${t('VAT included')}</small></th>
<th scope="col">${t('Price')}<small>${t('Per show')}</small></th>
<th scope="col" class="price-compact-action-col"><span class="sr-only">${t('Choose plan')}</span></th>
</tr></thead>
<tbody>${rows}</tbody></table>`;
};
// strings the build itself writes into locale pages
const BUILD_KEYS = ['{minutes} person-minutes', '/show', '{total} total', '{total} / 4 wks', '{total} / yr', 'Up to', 'Per show · VAT included', 'Subscribers or followers', 'One show', 'Pay once, no subscription', '5-pack', '5 shows, pay once', '10-pack', '10 shows, pay once', 'Weekly host', '4 shows every 4 weeks', 'Monthly host', '12 shows a year', 'Recommended', 'Choose plan', 'from', 'Price', 'Per show', 'VAT included', 'Select', 'Language', 'The legal text is available in English only for now.'];
// Legal pages are never machine-translated: in every locale their <main> stays the
// English text (lang="en"), under a one-line note in the locale's language. Drafted
// translations wait, unpublished, in i18n-drafts/ until the owner approves a language.
const LEGAL = ['/privacy/', '/terms/', '/payment-and-refund-policy/'];
const legalSkip = (html, url) => LEGAL.includes(url) ? html.replace('<main id="main">', '<main id="main" lang="en" data-i18n-skip>') : html;
// <time datetime="YYYY-MM-DD"> shows the date in the locale's own format (Intl)
const localDates = (html, loc) => html.replace(/(<time datetime="(\d{4}-\d{2}-\d{2})">)[^<]*(<\/time>)/g, (_, a, iso, z) => {
  const parts = new Intl.DateTimeFormat(loc.lang, { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' }).formatToParts(new Date(iso + 'T00:00:00Z'));
  const last = parts.findLastIndex((p) => p.type !== 'literal');
  return a + parts.slice(0, last + 1).map((p) => p.value).join('') + z;
});

const walk = (d) => fs.readdirSync(d, { withFileTypes: true }).flatMap((e) =>
  e.isDirectory() ? walk(path.join(d, e.name)) : [path.join(d, e.name)]);
const urlOf = (f, root) => '/' + path.relative(root, f).split(path.sep).join('/').replace(/index\.html$/, '');
const NAV = ['/how-it-works/', '/pricing/', '/earn/'];

// English page with partials expanded (prices still a marker)
// The one place a page may name Google: the analytics partial, verbatim (check()).
const analyticsSnippet = gaId ? read('partials/analytics.html').replaceAll('GA_MEASUREMENT_ID', gaId) : '';
const expand = (src, url) => src
  .replace(/<!--@include analytics-->\n?/g, () => analyticsSnippet)
  .replace(/<!--@include ([\w-]+)-->/g, (_, name) => {
    let html = read(`partials/${name}.html`).replace(/\n$/, '');
    // the footer "Cookie settings" link only exists when GA does
    if (name === 'footer' && !gaId) html = html.replace(/<li hidden><a [^>]*data-cookie-settings[^>]*>[^<]*<\/a><\/li>/, '');
    // mark the nav link to the current page
    if (name !== 'nav' || !NAV.includes(url)) return html;
    return html.replace(/<a\b[^>]*>/g, (tag) =>
      tag.includes(`href="${url}"`) ? tag.slice(0, -1) + ' aria-current="page">' : tag,
    );
  });

const htmlPages = walk('public').filter((f) => f.endsWith('.html')).sort();
const pageUrls = new Set(htmlPages.map((f) => urlOf(f, 'public')).filter((u) => u.endsWith('/')));

// every key that belongs in common.json: partials, scripts, build strings
const scriptSources = () => [...walk('public/assets').filter((f) => f.endsWith('.js')), 'partials/analytics.html'];
const commonKeys = () => [...new Set([
  ...fs.readdirSync('partials').filter((f) => f.endsWith('.html')).flatMap((f) => keysOf(read(`partials/${f}`)).map((k) => k.key)),
  ...scriptSources().flatMap((f) => jsKeys(read(f))),
  ...BUILD_KEYS,
])];

if (TODO) {
  const common = commonKeys(), commonSet = new Set(common);
  for (const loc of LOCALES.filter((l) => l.path)) {
    const dir = path.join(I18N, loc.path);
    const files = { common };
    for (const f of htmlPages) {
      const url = urlOf(f, 'public');
      files[pageFile(url)] = [...new Set(keysOf(legalSkip(expand(read(f), url), url)).map((k) => k.key))].filter((k) => !commonSet.has(k));
    }
    for (const [file, keys] of Object.entries(files)) {
      const old = loadTable(dir, file), next = {};
      for (const k of keys) next[k] = old[k] ?? '';
      const out = path.join(dir, file + '.json');
      fs.mkdirSync(path.dirname(out), { recursive: true });
      fs.writeFileSync(out, JSON.stringify(next, null, 1) + '\n');
      const empty = Object.values(next).filter((v) => !v).length;
      if (empty) console.log(`${out}: ${empty} to translate`);
    }
  }
  process.exit(0);
}

if (!CHECK) {
  fs.rmSync('dist', { recursive: true, force: true });
  fs.cpSync('public', 'dist', { recursive: true });
}
const ACTIVE = CHECK ? LOCALES.filter((l) => (l.path || 'en') === CHECK) : LOCALES;
if (!ACTIVE.length) throw new Error(`check: unknown locale ${CHECK}`);

// The language selector: the disclosure pattern. <summary> is the native toggle button
// (exposes expanded/collapsed) and the list holds plain links, so it works without JS;
// site.js adds Escape and outside click, and remembers the choice for the app.
const href = (loc, url) => (loc.path ? `/${loc.path}` : '') + url;
const langMenu = (cur, url, label) => {
  const target = (l) => href(l, pageUrls.has(url) ? url : '/'); // 404: each language's home
  return `<details class="lang-menu"><summary class="lang-btn" aria-label="${label}: ${cur.name}"><span class="lang-full">${cur.name}</span><span class="lang-short" aria-hidden="true">${cur.short}</span><svg class="lang-chev" viewBox="0 0 10 6" aria-hidden="true" focusable="false"><path d="M1 1l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg></summary>` +
    `<ul class="lang-list" aria-label="${label}">` + LOCALES.map((l) =>
      `<li><a href="${target(l)}" hreflang="${l.lang}" lang="${l.lang}" data-lang="${l.lang}"${l === cur ? ' aria-current="page"' : ''}>${l.name}</a></li>`).join('') + '</ul></details>';
};

// <head>: hreflang alternates after the canonical, og:locale after og:type
const seoHead = (html, loc, url) => {
  if (pageUrls.has(url)) {
    const alts = LOCALES.map((l) => `<link rel="alternate" hreflang="${l.lang}" href="${SITE}${href(l, url)}">`).join('\n') +
      `\n<link rel="alternate" hreflang="x-default" href="${SITE}${url}">`;
    html = html.replace(/(<link rel="canonical" href=")[^"]*(">)/, (_, a, z) => `${a}${SITE}${href(loc, url)}${z}\n${alts}`);
  }
  const og = `<meta property="og:locale" content="${loc.og}">` + LOCALES.filter((l) => l !== loc).map((l) => `\n<meta property="og:locale:alternate" content="${l.og}">`).join('');
  return html.replace(/(<meta property="og:type" content="[^"]*">)/, `$1\n${og}`);
};

// Internal links in a locale page point at that locale's copy. /app and /app/* belong
// to the app, never get a prefix, and carry ?lang=<code> instead (on every locale).
// The app's root-mounted document pages (deploy/qnastage-app/worker.mjs, e.g. /start
// and /checkout) are app links too: no locale prefix, ?lang=<code> instead.
const appPage = (p) => {
  const path = p.replace(/[?#].*$/, '');
  return path !== '/' && (appPages.has(path) || isAskDocument(path));
};
const isApp = (p) => p === '/app' || p.startsWith('/app/') || p.startsWith('/app?') || p.startsWith('/app#') || appPage(p);
const withLang = (p, loc) => { const [base, hash = ''] = p.split('#'); return `${base}${base.includes('?') ? '&' : '?'}lang=${loc.lang}${hash ? '#' + hash : ''}`; };
const rewriteLinks = (html, loc, file) => html.replace(/(\shref=")(\/[^"]*)(")/g, (all, a, p, z) => {
  if (isApp(p)) return /[?&]lang=/.test(p) ? all : a + withLang(p, loc) + z;
  if (!loc.path) return all;
  const page = p.replace(/[?#].*$/, '');
  if (pageUrls.has(page)) return a + `/${loc.path}` + p + z;
  if (/\.[a-z0-9]+$/i.test(page)) return all; // a file: /assets/..., /favicon.svg
  throw new Error(`${file}: link ${p} is not a page of this site`);
});

const stamp = (html, f) => html.replace(/(["'])\/assets\/([\w.-]+\.(?:css|js))\1/g, (_, q, name) => {
  // /assets/* is cached for a day under a fixed name, so a deploy could pair new HTML
  // with yesterday's CSS. Give every CSS/JS link a content hash so each deploy busts it.
  const file = path.join('public', 'assets', name);
  if (!fs.existsSync(file)) throw new Error(`${f}: missing asset /assets/${name}`);
  const v = crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex').slice(0, 10);
  return `${q}/assets/${name}?v=${v}${q}`;
});

const check = (out, f, url) => {
  // fail the build on any marker left unexpanded (typo, odd spacing, unknown name)
  const left = out.match(/<!--\s*@[^>]*-->|<!--\s*@|\{\{/);
  if (left) throw new Error(`${f}: unexpanded marker ${left[0]}`);
  if (!f.endsWith('.html')) return;
  // aria-current: on the nav link of the four nav pages, plus the current language
  const want = (NAV.includes(url) ? 1 : 0) + 1;
  if (out.split('aria-current="page"').length - 1 !== want) throw new Error(`${f}: expected ${want} aria-current`);
  // every page carries the analytics partial exactly once when an ID is set, and
  // nothing of it otherwise; consent first: outside that one verbatim copy no page
  // may name Google Analytics or Tag Manager at all (no static tag of any shape)
  if (gaId && out.split(analyticsSnippet).length !== 2) throw new Error(`${f}: Google Analytics partial missing or repeated`);
  if (/googletagmanager\.com|google-analytics\.com|analytics\.google\.com/i.test(gaId ? out.replace(analyticsSnippet, '') : out)) throw new Error(`${f}: Google Analytics outside the consent partial`);
  // with no ID, no page may keep any trace of the consent UI (the footer strip is a regex)
  if (!gaId && /ga-consent|data-cookie-settings|>Cookie settings<\/a>/.test(out)) throw new Error(`${f}: consent UI present without an ID`);
  // every JSON-LD block must parse
  for (const m of out.matchAll(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g)) {
    try { JSON.parse(m[1]); } catch (e) { throw new Error(`${f}: JSON-LD does not parse: ${e.message}`); }
  }
};

// Core pages carry WebPage + BreadcrumbList JSON-LD that matches the page's own <title>,
// description, canonical and language (Home > page), in every locale.
const CORE = ['/how-it-works/', '/pricing/', '/for-your-audience/', '/about/tech-stack/'];
const checkCoreLd = (out, f, loc, url) => {
  if (!CORE.includes(url)) return;
  const lds = [...out.matchAll(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g)].map((m) => JSON.parse(m[1]));
  const page = lds.find((d) => d['@type'] === 'WebPage'), crumbs = lds.find((d) => d['@type'] === 'BreadcrumbList');
  if (!page || !crumbs) throw new Error(`${f} (${loc.lang}): missing ${page ? 'BreadcrumbList' : 'WebPage'} JSON-LD`);
  const self = `${SITE}${href(loc, url)}`, home = `${SITE}${href(loc, '/')}`;
  const title = plain(out.match(/<title>([^<]*)<\/title>/)[1]);
  const desc = (out.match(/<meta name="description" content="([^"]*)"/) || [])[1];
  const bad = [];
  if (`${page.name} — QnAStage.tv` !== title) bad.push('name is not the <title> without " — QnAStage.tv"');
  if (page.description !== desc) bad.push('description is not the meta description');
  if (page.url !== self) bad.push(`url is not ${self}`);
  if (page.inLanguage !== loc.lang) bad.push(`inLanguage is not ${loc.lang}`);
  if (page.isPartOf?.['@id'] !== `${SITE}/#website` || page.publisher?.['@id'] !== `${SITE}/#organization`) bad.push('isPartOf/publisher must reference the home WebSite/Organization @id');
  const items = crumbs.itemListElement || [];
  if (items.length !== 2 || items[0].item !== home || items[1].item !== self || items.some((it, i) => it.position !== i + 1 || !it.name)) bad.push('BreadcrumbList must be Home > this page');
  if (bad.length) throw new Error(`${f} (${loc.lang}): ${bad.join('; ')}`);
};

// Every guide article (not the /guides/ hub) carries Article + BreadcrumbList
// JSON-LD that matches the page's title, description, canonical and language.
const checkGuideLd = (out, f, loc, url) => {
  if (!url.startsWith('/guides/') || url === '/guides/') return;
  const lds = [...out.matchAll(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g)].map((m) => JSON.parse(m[1]));
  const article = lds.find((d) => d['@type'] === 'Article'), crumbs = lds.find((d) => d['@type'] === 'BreadcrumbList');
  if (!article || !crumbs) throw new Error(`${f} (${loc.lang}): missing ${article ? 'BreadcrumbList' : 'Article'} JSON-LD`);
  const self = `${SITE}${href(loc, url)}`, home = `${SITE}${href(loc, '/')}`, guides = `${SITE}${href(loc, '/guides/')}`;
  const decode = (value) => value.replaceAll('&amp;', '&').replaceAll('&#39;', "'").replaceAll('&quot;', '"');
  const desc = decode((out.match(/<meta name="description" content="([^"]*)"/) || [])[1] || '');
  const image = (out.match(/<meta property="og:image" content="([^"]*)"/) || [])[1];
  const bad = [];
  if (!article.headline) bad.push('missing headline');
  if (article.description !== desc) bad.push('description is not the meta description');
  if (article.mainEntityOfPage !== self) bad.push(`mainEntityOfPage is not ${self}`);
  if (article.inLanguage !== loc.lang) bad.push(`inLanguage is not ${loc.lang}`);
  if (article.image !== image) bad.push('image is not the og:image');
  if (article.author?.name !== 'QnAStage.tv' || article.publisher?.name !== 'QnAStage.tv') bad.push('author/publisher must be QnAStage.tv');
  const items = crumbs.itemListElement || [];
  if (items.length !== 3 || items[0].item !== home || items[1].item !== guides || items[2].item !== self
      || items.some((it, i) => it.position !== i + 1 || !it.name) || items[2].name !== article.headline) {
    bad.push('BreadcrumbList must be Home > Guides > this guide');
  }
  if (bad.length) throw new Error(`${f} (${loc.lang}): ${bad.join('; ')}`);
};

const checkGuideLlms = () => {
  const llms = read('dist/llms.txt');
  const slugs = fs.readdirSync('public/guides', { withFileTypes: true }).filter((d) => d.isDirectory()).map((d) => d.name);
  for (const slug of slugs) {
    const pathUrl = `/guides/${slug}/`;
    if (!new RegExp(`^- https://qnastage\\.tv${pathUrl.replaceAll('/', '\\/')} — `, 'm').test(llms)) {
      throw new Error(`llms.txt: missing guide ${pathUrl}`);
    }
  }
};

// every locale page must have these, or the build fails
const checkLocale = (out, f, loc, url) => {
  const need = [[`<html lang="${loc.lang}">`, 'lang attribute'], ['class="lang-menu"', 'language selector']];
  if (pageUrls.has(url)) {
    need.push([`<link rel="canonical" href="${SITE}${href(loc, url)}">`, 'self canonical']);
    for (const l of LOCALES) need.push([`<link rel="alternate" hreflang="${l.lang}" href="${SITE}${href(l, url)}">`, `hreflang ${l.lang}`]);
    need.push([`<link rel="alternate" hreflang="x-default" href="${SITE}${url}">`, 'hreflang x-default']);
  }
  need.push([`<meta property="og:locale" content="${loc.og}">`, 'og:locale']);
  for (const [s, what] of need) if (!out.includes(s)) throw new Error(`${f}: missing ${what}`);
  if (loc.path) {
    const title = plain(out.match(/<title>([^<]*)<\/title>/)[1]);
    const desc = (out.match(/<meta name="description" content="([^"]*)"/) || [])[1] || '';
    if (title.length > 70) throw new Error(`${f}: <title> is ${title.length} characters (keep it near 60)`);
    if (desc.length > 170) throw new Error(`${f}: meta description is ${desc.length} characters (keep it near 160)`);
  }
};

const tables = Object.fromEntries(LOCALES.filter((l) => l.path).map((l) => [l.path, { common: loadTable(path.join(I18N, l.path), 'common') }]));
const commonSet = new Set(commonKeys());
const problems = [], missing = [];
for (const l of ACTIVE.filter((x) => x.path))
  for (const k of Object.keys(tables[l.path].common)) if (!commonSet.has(k)) problems.push(`i18n/${l.path}/common.json: unused key ${JSON.stringify(k)}`);
const jsStrings = [...new Set(scriptSources().flatMap((f) => jsKeys(read(f))))];

for (const f of walk('public')) {
  if (!/\.(html|txt)$/.test(f)) continue;
  const url = urlOf(f, 'public');
  const english = expand(read(f), url);
  for (const loc of f.endsWith('.html') ? ACTIVE : [LOCALES[0]]) {
    let out = english, t = (k) => k, translateBuild = (k) => k;
    if (loc.path) {
      const page = loadTable(path.join(I18N, loc.path), pageFile(url)), common = tables[loc.path].common, used = new Set();
      t = (k) => { used.add(k); return page[k] || common[k] || undefined; };
      const tr = translateHtml(legalSkip(out, url), t);
      missing.push(...tr.missing.map((m) => ({ ...m, loc: loc.path, file: `${I18N}/${loc.path}/${pageFile(url)}.json` })));
      problems.push(...tr.problems.map((p) => `${loc.path}${url}: ${p}`));
      out = translateLd(tr.html, (k) => { const v = t(k); if (!v) missing.push({ key: k, where: 'json-ld', loc: loc.path, file: `${I18N}/${loc.path}/${pageFile(url)}.json` }); return v; },
        (u) => u.startsWith(SITE + '/') && pageUrls.has(u.slice(SITE.length)) ? SITE + href(loc, u.slice(SITE.length)) : u, loc.lang);
      for (const k of Object.keys(page)) if (!used.has(k)) problems.push(`i18n/${loc.path}/${pageFile(url)}.json: unused key ${JSON.stringify(k)}`);
      translateBuild = (k) => t(k) || (missing.push({ key: k, where: 'build', loc: loc.path, file: `${I18N}/${loc.path}/common.json` }), k);
      out = out.replace('<html lang="en">', `<html lang="${loc.lang}">`)
        .replace(/(<meta property="og:url" content=")https:\/\/qnastage\.tv(\/[^"]*)(">)/, (all, a, u, z) => pageUrls.has(u) ? a + SITE + href(loc, u) + z : a + SITE + `/${loc.path}` + u + z);
      if (LEGAL.includes(url)) out = out.replace(' data-i18n-skip>', '>').replace('<div class="hero-art">', `<div class="hero-art" lang="${loc.lang}">`).replace('<div class="prose">', `<div class="prose"><p class="draft-flag" role="note" lang="${loc.lang}">${translateBuild('The legal text is available in English only for now.')}</p>`);
      out = localDates(out, loc);
      // strings for scripts (site.js etc. read window.QNASTAGE_T through their t())
      const js = Object.fromEntries(jsStrings.map((k) => [k, translateBuild(k)]));
      out = out.replace('<meta charset="utf-8">', `<meta charset="utf-8">\n<script>window.QNASTAGE_T=${JSON.stringify(js).replace(/</g, '\\u003c')}</script>`);
      out = rewriteLinks(out, loc, f);
      out = out.replace(/(href="https:\/\/committedme\.com\/)en(\/articles\/[^"]+" data-committedme-locale)/g,
        (_, prefix, article) => prefix + loc.path + article);
    } else {
      out = rewriteLinks(out, loc, f);
    }
    if (f.endsWith('.html')) {
      out = out.replace('<!--@langmenu-->', () => langMenu(loc, url, loc.path ? t('Language') || 'Language' : 'Language'));
      out = seoHead(out, loc, url);
    }
    out = out.replaceAll(/<!--@prices-compact-->|<!--@prices-->|\{\{bands\}\}/g, (m, i, all) => {
      if (all.indexOf(m) !== i) throw new Error(`${f}: duplicate marker ${m}`);
      // Pricing links point to the app checkout, outside the localized marketing pages.
      if (m === '{{bands}}') return llmsBands;
      return m === '<!--@prices-compact-->' ? compactPriceTable(loc, translateBuild) : priceTable(loc, translateBuild);
    });
    out = out.replaceAll('{{singleStart}}', () => euro(loc).format(bands[0].single));
    out = out.replaceAll('{{lowestStart}}', () => euro(loc).format(Math.min(...showPrices(bands[0]))));
    out = out.replace('<!--@studio-offer-data-->', () =>
      `<script id="qna-studio-offer-data" type="application/json">${JSON.stringify(studioOffers).replace(/</g, '\\u003c')}</script>`,
    );
    check(out, f, url);
    if (f.endsWith('.html')) { checkLocale(out, f, loc, url); checkCoreLd(out, f, loc, url); checkGuideLd(out, f, loc, url); }
    if (CHECK) continue;
    const dest = path.join('dist', loc.path, path.relative('public', f));
    fs.mkdirSync(path.dirname(dest), { recursive: true });
    fs.writeFileSync(dest, stamp(out, f));
  }
}
if (missing.length || problems.length) {
  const byFile = {};
  for (const m of missing) (byFile[commonSet.has(m.key) ? path.join(I18N, m.loc, "common.json") : m.file] ??= new Set()).add(m.key);
  const lines = Object.entries(byFile).map(([file, keys]) => `  ${file}: ${keys.size} missing, e.g. ${JSON.stringify([...keys][0])}`);
  throw new Error(`translations incomplete (run \`node build.mjs todo\`, then fill the empty values):\n${lines.join('\n')}\n${problems.map((p) => '  ' + p).join('\n')}`);
}
if (CHECK) { console.log(`${CHECK}: all translations present and well-formed`); process.exit(0); }

// Every English page exists in every locale (the loop above writes them; this proves it).
for (const f of htmlPages) for (const loc of LOCALES.filter((l) => l.path)) {
  const dest = path.join('dist', loc.path, path.relative('public', f));
  if (!fs.existsSync(dest)) throw new Error(`${dest}: missing locale page`);
}
checkGuideLlms();
// /app and /app/* belong to the app on this origin: the landing never writes there.
for (const l of LOCALES) if (fs.existsSync(path.join('dist', l.path, 'app'))) throw new Error(`dist/${l.path ? l.path + '/' : ''}app: the landing must never write under /app (the app owns it)`);

// Sitemap <lastmod>: the date of the last commit touching each page's source file
// in public/ (and, for a locale URL, its translation table). A shallow clone would
// give every page the same wrong date, so it and a missing git fail the build; a page
// with no commit yet (new, uncommitted) gets no <lastmod> rather than an invented one.
// public/sitemap.xml lists English URLs only; the build adds each locale's URL with
// xhtml:link alternates.
const git = (...args) => execFileSync('git', args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'], maxBuffer: 64 << 20 }).trim();
// one git call: the newest commit date of every file under public/ and i18n/
const lastCommit = new Map();
{
  let date = '';
  for (const line of git('log', '--format=%x00%cs', '--name-only', '--relative', '--', 'public', 'i18n').split('\n')) {
    if (line.startsWith('\0')) date = line.slice(1);
    else if (line && !lastCommit.has(line)) lastCommit.set(line, date);
  }
}
if (git('rev-parse', '--is-shallow-repository') !== 'false') throw new Error('sitemap lastmod: shallow git clone; fetch full history (actions/checkout fetch-depth: 0)');
let pages = 0;
const sitemapSrc = read('dist/sitemap.xml');
const sitemap = sitemapSrc
  .replace('<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">', '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">')
  .replace(/<url><loc>https:\/\/qnastage\.tv(\/[^<]*)<\/loc><\/url>/g, (all, url) => {
    pages++;
    const src = path.join('public', url, 'index.html');
    if (!url.endsWith('/') || !fs.existsSync(src)) throw new Error(`sitemap.xml: no page source ${src} for ${url}`);
    const alts = LOCALES.map((l) => `<xhtml:link rel="alternate" hreflang="${l.lang}" href="${SITE}${href(l, url)}"/>`).join('') +
      `<xhtml:link rel="alternate" hreflang="x-default" href="${SITE}${url}"/>`;
    return LOCALES.map((loc) => {
      const srcs = [src, ...(loc.path ? [path.join('i18n', loc.path, pageFile(url) + '.json')] : [])];
      const dates = srcs.map((s) => lastCommit.get(s.split(path.sep).join('/'))).filter(Boolean);
      if (dates.length < srcs.length) console.warn(`sitemap.xml: ${srcs.join(' + ')} not all committed yet; ${href(loc, url)} gets no <lastmod>`);
      for (const d of dates) if (!/^\d{4}-\d{2}-\d{2}$/.test(d)) throw new Error(`sitemap.xml: bad git date ${d} for ${src}`);
      const lastmod = dates.length === srcs.length ? `<lastmod>${dates.sort().at(-1)}</lastmod>` : '';
      return `<url><loc>${SITE}${href(loc, url)}</loc>${lastmod}${alts}</url>`;
    }).join('\n  ');
  });
// every <url> entry must be the one-line shape above, or it would silently miss its date
if (pages === 0 || pages !== sitemapSrc.split('<url>').length - 1) throw new Error('sitemap.xml: entry not in the one-line <url><loc>…</loc></url> shape');
fs.writeFileSync('dist/sitemap.xml', sitemap);
