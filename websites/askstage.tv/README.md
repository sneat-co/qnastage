# askstage.tv

Landing site for AskStage.tv: a call-in show for a creator's live stream. Static HTML, CSS and a little JavaScript in `public/`, built into `dist/` by `pnpm build` (`node build.mjs`, no dependencies) and served as Cloudflare Workers static assets (worker `askstage-tv`), the same stack as `websites/agendum.app`.

The visual design is direction 4b "Raised Hands" with the final 1b logo. The brand is always written "AskStage.tv", and the wordmark is one line of live text at one size, with no pill: "Ask" bold ink, "Stage" regular ink, ".tv" bold purple (#653c87).

```sh
pnpm install
pnpm build                                  # public/ + partials/ + prices.json -> dist/
python3 -m http.server 4330 --directory dist # local preview
```

## Editing shared parts

The header/nav, footer and early-access dialog are one copy each in `partials/` (`nav.html`, `footer.html`, `dialog.html`). Pages in `public/` hold a marker line such as `<!--@include nav-->`, and `pnpm build` expands it into `dist/`. To change one, edit the partial and rebuild; never edit the expanded copy in `dist/`. The nav link to the current page gets `aria-current="page"` automatically. A new partial is a new `partials/<name>.html` plus `<!--@include <name>-->` in the pages.

The six price bands live only in `prices.json`. `<!--@prices-->` (home and pricing pages) and `{{bands}}` (`public/llms.txt`) are rendered from it at build time. Prices quoted in prose, such as "From €9", are still written by hand.

Google Analytics 4 is off until `analytics.json` has a `ga4MeasurementId` (empty today: there is no GA4 property for AskStage.tv yet; never reuse another site's ID). With an ID, `<!--@include analytics-->` in every page head expands `partials/analytics.html`: Consent Mode v2, analytics storage denied by default in the EEA/UK with a consent banner shown only there (country from `/cdn-cgi/trace`), the choice kept in `localStorage` (`ga-consent`), Google Signals and ad personalisation off, and a footer "Cookie settings" link that asks again. With an empty ID the build emits none of it, not even the footer link, and it fails if any page disagrees. To test locally, set a fake ID such as `G-TEST123456`, build, then call `askstageCookieSettings()` in the console (the trace check fails off Cloudflare). Cloudflare Web Analytics is cookieless and is switched on in the Cloudflare dashboard, not in code.

`/assets/*` is cached for a day under a fixed name, so `pnpm build` adds a content hash to every CSS and JS link (`/assets/site.css?v=<hash>`). A deploy that changes the stylesheet therefore reaches visitors at once, and HTML never runs against an older stylesheet. Write plain `/assets/<file>.css` or `.js` links in `public/`; the build versions them and fails on a missing file.

`sitemap.xml` lists URLs only; `pnpm build` adds each `<lastmod>` from `git log -1 --format=%cs` of that page's `public/.../index.html`. It needs full git history: a shallow clone fails the build (both workflows check out with `fetch-depth: 0`), and a page not yet committed gets no `<lastmod>`. A new page needs a one-line `<url><loc>…</loc></url>` entry.

The How it works page loads `assets/flow-demo.js` for its flow demo (one question from asking to on air, on the viewer's page and the host's queue). It steps only while on screen, has a Pause/Play button, and does not play by itself under `prefers-reduced-motion`; its states are `data-on="<steps>"` attributes shown by the `data-step` of `.flow`. It is an illustration and sends nothing.

The hero art ships as `hero.webp` (1200×800) and `hero-768.webp` (768×512, for phones), chosen by `srcset`/`sizes` on each `<source>`. Both are exactly 3:2, so the `object-fit: cover` crop is the same whichever loads; a new size must keep 3:2.

`public/_headers` sends HSTS (`max-age=31536000`, no `includeSubDomains`, no `preload`) on every path, and `X-Robots-Tag: noindex` only on the `workers.dev` host (a host-placeholder rule), so only askstage.tv is indexed.

Deploys go through `.github/workflows/deploy-askstage-tv.yml` on push to `main` touching this directory. The site is served at `https://askstage.tv/` (a Workers custom domain in `wrangler.jsonc`) and still on Cloudflare's `workers.dev` URL. `www.askstage.tv` is to be redirected to the apex by a 301 zone Redirect Rule (pending: needs a dashboard change; until then www does not resolve) in the Cloudflare dashboard (Rules → Redirect Rules), with a proxied placeholder `AAAA www 100::` DNS record so the rule receives the requests. Neither lives in this repo.

Placeholders, not product decisions:

- The "Host your AMA" and "Prepare your AMA video show now!" buttons open a waitlist-style dialog that collects nothing (`TODO(waitlist)` in `public/assets/site.js` and `partials/dialog.html`).
- `/privacy/` and `/terms/` are marked "Draft — not legal text". The privacy page names Petamatic Limited as controller; its contact address is still to be added.
