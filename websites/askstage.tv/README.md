# askstage.tv

Landing site for AskStage.tv: a call-in show for a creator's live stream. Static HTML, CSS and a little JavaScript in `public/`, built into `dist/` by `pnpm build` (`node build.mjs`, no dependencies) and served as Cloudflare Workers static assets (worker `askstage-tv`), the same stack as `websites/agendum.app`.

The visual design is direction 4b "Raised Hands" with the final 1b logo. The brand is always written "AskStage.tv", and the wordmark is one line of live text at one size, with no pill: "Ask" bold ink, "Stage" regular ink, ".tv" bold purple (#653c87).

```sh
pnpm install
pnpm build                                  # public/ + partials/ + prices.json + i18n/ -> dist/
python3 -m http.server 4330 --directory dist # local preview
```

## Editing shared parts

The header/nav, footer and early-access dialog are one copy each in `partials/` (`nav.html`, `footer.html`, `dialog.html`). Pages in `public/` hold a marker line such as `<!--@include nav-->`, and `pnpm build` expands it into `dist/`. To change one, edit the partial and rebuild; never edit the expanded copy in `dist/`. The nav link to the current page gets `aria-current="page"` automatically. A new partial is a new `partials/<name>.html` plus `<!--@include <name>-->` in the pages.

The six audience price bands live in `prices.json`. The build uses the single-show amount and divides the weekly four-week total by four and the yearly monthly-show total by twelve to render the per-show comparison on home and pricing. The table labels each billing cadence. The same data supplies the starting single-show price and the English `llms.txt` overview.

Google Analytics 4 is off until `analytics.json` has a `ga4MeasurementId` (the dedicated AskStage.tv web stream in the Sneat Google Analytics account). With an ID, `<!--@include analytics-->` in every page head expands `partials/analytics.html`: Consent Mode v2, with analytics storage denied until a returning choice or the single Cloudflare country lookup (`/cdn-cgi/trace`) is applied. The banner asks in the EEA/UK and whenever the country is unknown. The choice is kept in `localStorage` (`ga-consent`), Google Signals and ad personalisation stay off, and the footer "Cookie settings" link asks again. With an empty ID the build emits none of it, not even the footer link, and it fails if any page disagrees. To test locally, set a fake ID such as `G-TEST123456`, build, and use a mock for `/cdn-cgi/trace` and the Google tag. An unavailable trace should open the banner without enabling cookies. Cloudflare Web Analytics is cookieless and is switched on in the Cloudflare dashboard, not in code.

Run the dependency-free GA4 consent tests from the repository root with `node --test websites/askstage.tv/analytics-consent.test.mjs`. The tests exercise the production partial in a Node VM with a mocked lookup, storage, and DOM.

`/assets/*` is cached for a day under a fixed name, so `pnpm build` adds a content hash to every CSS and JS link (`/assets/site.css?v=<hash>`). A deploy that changes the stylesheet therefore reaches visitors at once, and HTML never runs against an older stylesheet. Write plain `/assets/<file>.css` or `.js` links in `public/`; the build versions them and fails on a missing file.

`sitemap.xml` lists English URLs only (the build adds every locale URL, see Languages); `pnpm build` adds each `<lastmod>` from `git log -1 --format=%cs` of that page's `public/.../index.html`. It needs full git history: a shallow clone fails the build (both workflows check out with `fetch-depth: 0`), and a page not yet committed gets no `<lastmod>`. A new page needs a one-line `<url><loc>…</loc></url>` entry.

The How it works page loads `assets/flow-demo.js` for its flow demo (one question from asking to on air, on the viewer's page and the host's queue). It steps only while on screen, has a Pause/Play button, and does not play by itself under `prefers-reduced-motion`; its states are `data-on="<steps>"` attributes shown by the `data-step` of `.flow`. It is an illustration and sends nothing.

The hero art ships as `hero.webp` (1200×800) and `hero-768.webp` (768×512, for phones), chosen by `srcset`/`sizes` on each `<source>`. Both are exactly 3:2, so the `object-fit: cover` crop is the same whichever loads; a new size must keep 3:2.

`public/_headers` sends HSTS (`max-age=31536000`, no `includeSubDomains`, no `preload`) on every path, and `X-Robots-Tag: noindex` only on the `workers.dev` host (a host-placeholder rule), so only askstage.tv is indexed.

Deploys go through `.github/workflows/deploy-askstage-tv.yml` on push to `main` touching this directory. The default Wrangler config uses the `askstage-app` service binding, so the reviewed application Worker and its exact checkout artifact must already be available before publishing these marketing links. The site is served at `https://askstage.tv/` (a Workers custom domain in `wrangler.jsonc`) and still on Cloudflare's `workers.dev` URL. `www.askstage.tv` is to be redirected to the apex by a 301 zone Redirect Rule (pending: needs a dashboard change; until then www does not resolve) in the Cloudflare dashboard (Rules → Redirect Rules), with a proxied placeholder `AAAA www 100::` DNS record so the rule receives the requests. Neither lives in this repo.

Placeholders, not product decisions:

- The "Host your AMA" and "Prepare your AMA video show now!" buttons open a waitlist-style dialog that collects nothing (`TODO(waitlist)` in `public/assets/site.js` and `partials/dialog.html`).
- `/privacy/` and `/terms/` are marked "Draft — not legal text". The privacy page names Petamatic Limited as controller and lists privacy@askstage.tv for privacy questions.

## Languages

English (default, at `/`) plus Spanish `/es/`, German `/de/`, French `/fr/`, Brazilian Portuguese `/pt-br/` and Russian `/ru/` (`<html lang>`: es, de, fr, pt-BR, ru; no right-to-left languages). The list lives in `LOCALES` in `i18n.mjs`.

**One source of structure.** The English pages in `public/` and `partials/` are the only HTML. `pnpm build` writes each page once more per language (`dist/<locale>/...`), swapping every visible string for its translation from `i18n/<locale>/*.json`: `common.json` for the partials, the scripts and strings the build writes, and one file per page (`index.json`, `pricing.json`, `guides/live-ama-tips.json`, `404.json`, ...). The key is the English text itself, so English pages need no markers: a "segment" is a run of text plus inline tags (`<a>`, `<em>`, `<strong>`, `<br>`, ...) between block tags, plus the attributes people read (`alt`, `aria-label`, `title`, `placeholder`, `data-question`, meta and og descriptions) and the names, headlines and descriptions in JSON-LD. We chose this over per-locale HTML copies (a structure-parity guard would still let six copies of 250 KB drift) and over `data-i18n` keys (they would touch every line of the English pages): the cost is that any edit to an English string needs its five translations.

**Editing English.** Change the page, run `pnpm build`: it fails, listing each locale file with missing keys. Run `node build.mjs todo` to add the new keys (empty) to every table and drop keys no page uses any more, fill the empty values, rebuild. There is no fallback to English: a missing, empty or unused key fails the build. A translator can check one language without building: `node build.mjs check de` (with `ASKSTAGE_I18N_DIR=<dir>` for a copy of `i18n/`).

**What the build checks** in every translation: the same inline tags with the same attributes as the English (order and `<br>` may change); no ASCII `"` in attribute text; a translated `<title>` at most 70 characters and description at most 170 (aim for 60 and 160); SVG labels at most 1.6× the English (the build also shrinks a longer label's font-size in proportion, never below 70%, because figures have a fixed width). In every locale page: `<html lang>`, a self canonical, `hreflang` links for all six languages plus `x-default` (English), `og:locale` with `og:locale:alternate` (Spanish is `es_MX`: the copy is Latin-American, "video", "en vivo", "al aire"; `es_419` is a region code, not the language_TERRITORY form `og:locale` takes), and the language menu; and every English page has a page in every locale. Every JSON-LD block must parse, and the four core pages (`/how-it-works/`, `/pricing/`, `/for-your-audience/`, `/about/tech-stack/`) must carry WebPage JSON-LD (name = `<title>` without " — AskStage.tv", description = meta description, url = canonical, `inLanguage`, `isPartOf`/`publisher` = the home WebSite/Organization `@id`) plus a Home > page BreadcrumbList, in every locale. The sitemap lists every locale URL with `xhtml:link` alternates (`public/sitemap.xml` stays the English list; the build expands it).

**Generated per locale:** internal links point at the same locale (an unknown internal link fails the build); the price table formats numbers and euros with `Intl`, always grouping thousands (`9 €`, `€ 9` in pt-BR, `1.000` / `1 000`) and translates "Up to" and "/ show"; `<time datetime>` shows the date in the locale's format (`Intl`; its text is never a translation key); scripts get their strings from `window.ASKSTAGE_T`, injected into each locale page from `common.json`, and wrap them in `t('...')` (English falls back to the key, which is the English text).

**Legal pages are not machine-translated.** In every locale `/privacy/` and `/terms/` keep the English `<main>` (marked `lang="en"`), under a one-line note in the locale's language that the legal text is in English only for now; the nav, footer and head are translated. Draft translations are kept, unpublished, in `i18n-drafts/<locale>/` until the owner approves a language; to publish one, move its keys into the page table and drop that page from `LEGAL` for that locale in `build.mjs`.

**Language menu.** `<!--@langmenu-->` in `partials/nav.html` becomes a disclosure: a `<details>` whose `<summary>` (the native toggle, announced as expanded or collapsed) shows the current language, over a list (`aria-label` "Language" in each language) of plain links to the same page in each language. It uses native names and no flags, marks the current one with `aria-current="page"`, and gives each link `hreflang` and `lang`. It is not an ARIA `menu`: these are navigation links, and the disclosure works the same with or without JavaScript; `site.js` only adds Escape and outside click. Phones show the two-letter code; the menu sits beside the nav links on the second row. The 404 page links to each language's home page.

**Application routes.** Pricing links open the signed-out plan review at `/checkout`. The dispatcher forwards registered app documents, including `/purchases` and sign-in, and the application’s `/app/` assets to the bound Worker. It preserves tier and plan queries and strips cookies and authorization headers from static shell and asset requests. Marketing retains its own pages, assets and 404s. No locale prefix may be `app` (`i18n.mjs` refuses), and the build rejects output under `dist/app` or `dist/<locale>/app`.

**AMA search terms.** Every language keeps "AMA". Where English spells out "Ask Me Anything (AMA)": German and French keep "AMA (Ask Me Anything)" (the term those audiences search), Spanish "AMA (pregúntame lo que quieras)", Portuguese "AMA (pergunte o que quiser)", Russian «AMA (спросите меня о чём угодно)». Address: German du, French vous, Spanish tú, Portuguese você, Russian вы.
