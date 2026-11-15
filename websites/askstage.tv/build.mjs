// Build: copy public/ to dist/, then expand <!--@include name--> (partials/name.html)
// and <!--@prices--> / {{bands}} (prices.json) at build time. No dependencies.
// <!--@include analytics--> is Google Analytics: it expands to nothing while
// analytics.json has an empty ga4MeasurementId.
import { execFileSync } from 'node:child_process';
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

process.chdir(path.dirname(fileURLToPath(import.meta.url))); // run from any directory

const read = (f) => fs.readFileSync(f, 'utf8');
const bands = JSON.parse(read('prices.json'));
const priceList = '<dl class="price-list">' + bands.map((b, i) =>
  `<div class="price-row"><dt><small>${String(i + 1).padStart(2, '0')}</small>${b.label}</dt><dd>€${b.price}<span>/ show</span></dd></div>`).join('') + '</dl>';
// GA4 measurement ID: one place, analytics.json. Empty = no gtag script, no banner.
const gaId = JSON.parse(read('analytics.json')).ga4MeasurementId || '';
if (gaId && !/^G-[A-Z0-9]+$/.test(gaId)) throw new Error(`analytics.json: bad ga4MeasurementId ${gaId}`);
const llmsBands = bands.map((b) => `${b.label.replace(/–/g, '-').replace(/^Up/, 'up')} €${b.price}`).join('; ');

fs.rmSync('dist', { recursive: true, force: true });
fs.cpSync('public', 'dist', { recursive: true });

const walk = (d) => fs.readdirSync(d, { withFileTypes: true }).flatMap((e) =>
  e.isDirectory() ? walk(path.join(d, e.name)) : [path.join(d, e.name)]);

for (const f of walk('dist')) {
  if (!/\.(html|txt)$/.test(f)) continue;
  const url = '/' + path.relative('dist', f).replace(/index\.html$/, '');
  const out = read(f)
    .replace(/<!--@include analytics-->\n?/g, () => gaId ? read('partials/analytics.html').replaceAll('GA_MEASUREMENT_ID', gaId) : '')
    .replace(/<!--@include (\w+)-->/g, (_, name) => {
      let html = read(`partials/${name}.html`).replace(/\n$/, '');
      // the footer "Cookie settings" link only exists when GA does
      if (name === 'footer' && !gaId) html = html.replace(/<li hidden><a [^>]*data-cookie-settings[^>]*>[^<]*<\/a><\/li>/, '');
      // mark the nav link to the current page
      return name === 'nav' ? html.replace(`<a href="${url}">`, `<a href="${url}" aria-current="page">`) : html;
    })
    .replaceAll(/<!--@prices-->|\{\{bands\}\}/g, (m, i, all) => {
      if (all.indexOf(m) !== i) throw new Error(`${f}: duplicate marker ${m}`);
      return m === '{{bands}}' ? llmsBands : priceList;
    });
  // fail the build on any marker left unexpanded (typo, odd spacing, unknown name)
  const left = out.match(/<!--\s*@[^>]*-->|<!--\s*@|\{\{/);
  if (left) throw new Error(`${f}: unexpanded marker ${left[0]}`);
  // aria-current must land on exactly the four pages linked from the nav
  const want = ['/how-it-works/', '/pricing/', '/for-your-audience/', '/guides/'].includes(url) ? 1 : 0;
  if (f.endsWith('.html') && out.split('aria-current="page"').length - 1 !== want) throw new Error(`${f}: expected ${want} aria-current`);
  // every page carries GA exactly when an ID is set, and nothing of it otherwise
  if (f.endsWith('.html') && out.includes('googletagmanager.com') !== Boolean(gaId)) throw new Error(`${f}: Google Analytics ${gaId ? 'missing' : 'present without an ID'}`);
  // with no ID, no page may keep any trace of the consent UI (the footer strip is a regex)
  if (f.endsWith('.html') && !gaId && /ga-consent|data-cookie-settings|>Cookie settings<\/a>/.test(out)) throw new Error(`${f}: consent UI present without an ID`);
  // /assets/* is cached for a day under a fixed name, so a deploy could pair new HTML
  // with yesterday's CSS. Give every CSS/JS link a content hash so each deploy busts it.
  fs.writeFileSync(f, out.replace(/(["'])\/assets\/([\w.-]+\.(?:css|js))\1/g, (_, q, name) => {
    const file = path.join('public', 'assets', name);
    if (!fs.existsSync(file)) throw new Error(`${f}: missing asset /assets/${name}`);
    const v = crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex').slice(0, 10);
    return `${q}/assets/${name}?v=${v}${q}`;
  }));
}

// Sitemap <lastmod>: the date of the last commit touching each page's source file
// in public/. A shallow clone would give every page the same wrong date, so it and
// a missing git fail the build; a page with no commit yet (new, uncommitted) gets
// no <lastmod> rather than an invented one.
const git = (...args) => execFileSync('git', args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();
if (git('rev-parse', '--is-shallow-repository') !== 'false') throw new Error('sitemap lastmod: shallow git clone; fetch full history (actions/checkout fetch-depth: 0)');
let pages = 0;
const sitemapSrc = read('dist/sitemap.xml');
const sitemap = sitemapSrc.replace(/<url><loc>https:\/\/askstage\.tv(\/[^<]*)<\/loc><\/url>/g, (all, url) => {
  pages++;
  const src = path.join('public', url, 'index.html');
  if (!url.endsWith('/') || !fs.existsSync(src)) throw new Error(`sitemap.xml: no page source ${src} for ${url}`);
  const date = git('log', '-1', '--format=%cs', '--', src);
  if (!date) { console.warn(`sitemap.xml: ${src} has no commit yet; ${url} gets no <lastmod>`); return all; }
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) throw new Error(`sitemap.xml: bad git date ${date} for ${src}`);
  return `<url><loc>https://askstage.tv${url}</loc><lastmod>${date}</lastmod></url>`;
});
// every <url> entry must be the one-line shape above, or it would silently miss its date
if (pages === 0 || pages !== sitemapSrc.split('<url>').length - 1) throw new Error('sitemap.xml: entry not in the one-line <url><loc>…</loc></url> shape');
fs.writeFileSync('dist/sitemap.xml', sitemap);
