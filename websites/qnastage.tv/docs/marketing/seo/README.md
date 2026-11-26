# QnAStage SEO placeholders — Opus handoff

Status: DRAFT OUTLINES ONLY. Final decisions, content writing, translations and implementation are reserved for Opus when the user resumes that work. These files are review scaffolding, not approved page copy or product specifications. No public routes, navigation, sitemap, build configuration or application behavior are changed.

User direction: “You can use Terra or Sol to create placeholders of the pages and links between them. Like outline suggested content plan and suggested links. Leave to opus final decisions and implementation”.

Prepared on 19 November 2026 by native Codex Sol on the local Mac. Base: `sneat-co/sneat-sites` main `14b9071db33b421015715c2f3250f0bf48d2560f`. Product/source and research evidence, including limits, is in [research and capability notes](research.md).

## Opus decisions and implementation — 19 November 2026

Scope update from the user during this session: treat the whole MVP as implemented, launching together with this SEO work. Audience paid questions, revenue share and an affiliate program are also in MVP scope. The owner then supplied the creator referral and affiliate program terms (see [partner brief](pages/creator-partners.md)): the commission on hosting payments is MVP; the commission on creator earnings waits for paid boosts and tickets. Audience paid questions still have no specification of price, entitlement or refunds, so no page describes them yet; the brief's planned "paid boosts" may be the same feature, which the owner should confirm.

Implemented (English plus all five locales, build and tests passing):

1. `/guides/host-ama-youtube-live/`: host/moderator job split based on YouTube's moderator roles and pin rule; a spoken opening and Live Q&A prompt template; the one-question-per-minute limit and chat-replay behaviour; a new section on taking questions on a separate page alongside YouTube, with link rules for two surfaces. New YouTube facts came from YouTube Help excerpts returned by web search on 19 November; direct page fetches were blocked by this environment's network policy, so re-read the cited pages before publishing.
2. `/guides/bring-viewers-on-air-live-ama/`: new "When the call ends" section covering the thank-you and private follow-up, matching the private follow-up feature spec in `sneat-co/qnastage` (`spec/features/private-follow-up-rooms`).
3. `/how-it-works/`, `/` and `/for-your-audience/`: removed "At launch" hedges on the thank-you and private follow-up; added the private follow-up to the "It is" list.
4. `/guides/`: the JSON-LD ItemList now includes the measurable-goal guide.

Deliberately not changed, pending product definitions or a release switch:

- `/how-it-works/` "A charge to your viewers … coming later" and the matching `llms.txt` sentence: now inaccurate once paid questions ship; rewrite once their mechanics are defined.
- Launch-status copy: "Booking is not open yet" (home, pricing), "QnAStage.tv is not open yet" endings on three guides, `llms.txt`, draft privacy/terms. Flip these together with the real CTA destination at release.
- New pages from the briefs below (paid questions, ticketed events, creator hub, comparisons): none published. Paid-question and revenue-share pages can be reconsidered once their terms exist; ticketed events remain outside the confirmed scope.
- Creator partner page: **implemented 19 November** at `/partners/` in all six languages, from the [brief](pages/creator-partners.md), with an explain-only CTA (no referral-link route is wired yet). Linked from the footer, a pricing FAQ, How it works and the audience page; in the sitemap and `llms.txt`. Same day: "same features" wording now says "same tools; bigger sizes include more room time", with a room-time FAQ on pricing; paid questions are described as boosts (credits spent only when the question is taken on the show; 80% to the host after VAT), replacing "coming later". Rates decided the same day (backstage referral idea AR-O40): 25% of what the creator pays for hosting, VAT included (€25 per €100 paid), 12-month windows, and per-show room allowances of 600 person-minutes plus 600 per bracket; 10% of what the creator earns on audience revenue (AR-O41), from the costing in the referral idea's section 7b (backstage branch `qnastage-referrals`). Proposed per-tier room-minute allowances there would make the site's "Same features at every size" claim inaccurate (gate G10). Not built: its CTA, tense and payout statements depend on gates G1–G8 in the brief, and the English copy needs owner approval before translation.
- The recurring guide's "grow faster" title claim: resolved later the same day (title now "Why a regular AMA can help your channel grow"; slug unchanged).

Published later on 19 November, all six languages:

- `/guides/video-questions-live-ama/`, `/guides/host-ama-twitch/` and `/guides/paid-ama-questions/` (Super Chat, Bits, boosts and tickets compared).
- `/guides/earn-from-small-live-audience/`, from the [monetize-small-audience brief](pages/monetize-small-audience.md), narrowed to one distinct job: what YouTube and Twitch require before a creator can earn, and what a small audience can pay for before then, with a test plan, time budget and worksheet. Facts checked 19 November: YouTube fan funding needs YPP, age 18 and an available country; expanded YPP is 500 subscribers, 3 uploads in 90 days and 3,000 watch hours (or 3M Shorts views); full YPP is 1,000 subscribers with 4,000 hours (or 10M Shorts views), rising for new creators from 1 February 2027 to 8,000 hours or 20M Shorts views, with fan funding thresholds unchanged (support.google.com, fetched directly). Twitch: since 13 May 2026 any streamer can turn on Bits and subs but payouts need Affiliate or Partner; Affiliate is 25 followers, 4 hours on 4 days and an average of 3 viewers on 4 of those days within 30 days (help.twitch.tv and blog.twitch.tv via search excerpts; neither renders or resolves from this environment, so re-read before relying on them). The paid-questions guide's Bits eligibility line was corrected to match. QnAStage claims are limited to boosts (any channel; credits spent only when taken; 80% after VAT) and identity and payout verification before payout (product spec R9.1). Broad "how to monetize your audience" pages (merch, sponsors, courses) are deliberately not planned: off-product and dominated by generic listicles.
- `/guides/grow-as-ama-guest/` (user request): growing a channel by appearing as a guest or expert on other creators' AMAs — picking shows, pitching, preparing, on air, follow-up, a host section, and "bring your show to another channel" (QnAStage multi-destination RTMP simulcast, product spec R8.8a, MVP). Platform facts, read directly on support.google.com on 19 November: Go Live Together (mobile, one guest at a time, host responsible, ads to host), Collaborations (up to 10 collaborators, archived streams not active ones, revenue to the posting channel), collaboration tips ("think beyond subscriber count"). Twitch Stream Together, Shared Chat and Raids from help.twitch.tv search excerpts only. QnAStage claims: guest link opened in a browser, backstage camera/mic check, broadcast consent (R7.1a, R6.7, R7.4a); the show goes straight to YouTube or via an OBS browser source (owner: both work at launch). Not claimed: questions targeted at a guest (R5.3, P1), guest following/reminders.
- `/how-it-works/`: new "Going live" section (owner, 19 November: direct streaming to both YouTube and Twitch works at launch, and so does OBS). Two ways the show reaches the stream: straight from QnAStage.tv to YouTube or Twitch, or to several channels at once (spec R8.8a), with guests joining from a browser link; or added to OBS as a browser source. The guest and large-audience guides and `llms.txt` now say "YouTube or Twitch" for direct sending.
- `/guides/ama-for-large-audience/` (user request): why big channels and brands run AMAs (unprompted audience research, closeness, a human face for the brand, guests) and how to handle volume. QnAStage claims limited to MVP rows: text and video questions, one free vote per question, sorting by popularity/newest/unanswered (R5.9a), approval-first and a shared review queue (R5.20a, R5.21), pricing by audience size. Not claimed: polls (P5), AI moderation (P1), duplicate merging (P2), research exports.

## Quality-first selection

Latest user priority: “I would want seo content to be optimized for quality rather then quantity”. There is no page-count or word-count quota. Keywords are candidate vocabulary, not separate pages; improve/consolidate existing pages before expansion. The earlier desire for at least two articles is initial context, not authority to publish overlapping or weak material under the newer quality priority.

Reject or defer a candidate if it duplicates an existing intent, lacks a usable original artifact/evidence, relies on unsupported capability, or only summarizes generic advice. A publishable candidate needs a distinct reader job, credible current sources, truthful next action, reader usefulness and editorial/expert review appropriate to its claims. No invented expertise, metrics or screenshots.

First-batch recommendation for Opus: consider **two or three existing improvements at most**, and choose fewer or none until evidence is ready: caller guide with tested host/moderator cue sheet and viewer join/consent steps; YouTube guide with verified watch/ask flow; workflow page refreshed after release proof. These are recommendations, not approved scope or a minimum. New hub/articles and the six opportunity bets are backlog candidates that must earn their place.

## Opus: ordered preparation and decisions

The user subsequently authorized additional keyword/competitor research preparations, while reserving final writing and implementation for Opus. Read this index, then [current scope/release evidence](research.md), [keyword ledger](keyword-research.md), [competitor content samples](competitor-content.md), [existing content and six candidate bets](content-opportunities.md), then the relevant page briefs below.

Decide, in order: which user job to serve first; which existing pages to improve; which genuinely distinct pages to add; what each reader should do next; which capability claims have release evidence; what original example/asset makes the page useful. Routes, titles and translations follow those decisions. One useful page may serve several variants; do not create one page per keyword or country.

Before writing, refresh source scope, sampled competitor pages and current live CTA behavior. Record source/date/environment and distinguish intended MVP, implemented restricted source and publicly accepted behavior. Before implementation, refresh the translation/build contract, verify contextual entry/exit links and agree on the acceptance journey. [Build source](../../../build.mjs) copies `public/`; this research directory is excluded from publication.

Measurement experiment proposals, not current instrumentation: if Search Console access becomes available, export a dated baseline by query/page/country/device with clicks, impressions and CTR; record page changes and review after enough observations rather than promise a result or deadline. Separate discoverability from consented marketing CTA clicks and independently verified saved-show/activation evidence. Use the existing [Performance report dimensions](https://support.google.com/webmasters/answer/7576553?hl=en); account access and baseline are unverified.

Avoid outdated task lists: [Google's 2026 updates](https://developers.google.com/search/updates) say FAQ rich results stopped appearing from 7 May and `llms.txt` has no Google ranking/visibility effect. FAQs can still answer readers; do not sell schema or `llms.txt` as ranking gains. Prioritize [helpful original evidence](https://developers.google.com/search/docs/fundamentals/creating-helpful-content), accurate authorship and [avoid thin doorway/scaled pages](https://developers.google.com/search/docs/essentials/spam-policies). Review [link-shared content index controls](https://developers.google.com/search/docs/monitor-debug/prevent-abuse) separately before changing unlisted show indexing.

## Suggested acquisition journey

| Stage | Suggested connection | Observable good result to verify later |
| --- | --- | --- |
| Discover | Search → [small-audience guide](pages/first-live-qa-small-audience.md) or [format guide](pages/ticketed-livestream-vs-paid-questions.md) | Reader receives an actionable plan or understands what each paid format buys; no product capability is implied by the query. |
| Evaluate | Guide → [creator hub](pages/for-creators.md) | Reader can identify supported question/vote/moderation use cases and current limitations. |
| Understand | Hub → [live-Q&A workflow](pages/live-qa-platform.md) | Reader understands the organizer/audience flow and what is still restricted. |
| Consider action | Workflow → proposed `/shows/new` (sign-in expected) | Correct sign-in and return destination; future browser verification required. HTTP 200 alone does not verify activation. |
| Activate | Authenticated preparation → saved show → audience link | Future acceptance must prove a real saved show and a second participant submitting a typed question, host moderation and voting. This has NOT been verified by this SEO work. |
| Review | Host completes session → reviews actual attendance/questions | Proposed measurement, not a current analytics capability claim. |
| Refer (parallel path) | Footer, pricing FAQ, workflow and audience pages → [partner page](pages/creator-partners.md) → referral link once verified | A signed-in referrer copies a working link; a referred creator's first "New show" fixes attribution. Commission owed, balance credit and cash payout are verified separately (gates G2–G4). |

If the reader takes no action, the guide must still be useful. Marketing `data-host` buttons link to the app's `/start` page (channel, sign-in, first show); count a host activation there, not a button click.

## Linked page placeholders

This is a brief backlog, not a publishing batch or required page list. Priority is qualitative editorial fit, not measured demand. Every path below is a proposal, not a route created by this branch.

| Order / gate | Brief | Proposed destination / decision |
| --- | --- | --- |
| MVP, launch must-have | [Creator referral and affiliate program](pages/creator-partners.md) — draft copy and FAQ ready for review | `/partners/`; planned language and explain-only CTA until gates G1/G8 are verified. |
| Core hub | [For creators](pages/for-creators.md) | `/for-creators/` |
| Supported intent | [Live Q&A platform](pages/live-qa-platform.md) | Prefer improving `/how-it-works/`; `/live-qa-platform/` only with distinct intent. |
| Guide 1 | [First live Q&A with a small audience](pages/first-live-qa-small-audience.md) | `/guides/first-live-qa-small-audience/` |
| Guide 2 | [Ticketed livestream vs paid questions](pages/ticketed-livestream-vs-paid-questions.md) | `/guides/ticketed-livestream-vs-paid-questions/` |
| Optional guide | [Monetize a small audience](pages/monetize-small-audience.md) | `/guides/monetize-small-audience/`; assess overlap first. |
| GATED | [Paid live Q&A](pages/paid-live-qa.md) | `/paid-live-qa/`; audience monetization not verified available. |
| GATED | [Paid questions](pages/paid-questions.md) | `/paid-questions/`; distinguish async answers, priority and guaranteed answers. |
| GATED | [Ticketed live events](pages/ticketed-live-events.md) | `/ticketed-live-events/`; paid admission/access control not verified available. |
| Later / optional | [Comparisons and calculator](pages/future-tools.md) | Research candidates only; no final routes. |
| Idea brief (26 Nov 2026) | [Practice a not-listed Q&A before going public on YouTube](pages/practice-ama-before-going-public.md) | Proposed `/guides/practice-ama-before-going-public/`; idea only, see #211. Not authorized to write or publish the article from this brief alone. |

Core links: guide ↔ relevant guide; guide → hub → workflow; hub → guides; footer/pricing/workflow/audience → partners → pricing and workflow. Gated commercial briefs may inform future editorial decisions but must not become public “available now” pages. The existing [guide index source](../../../public/guides/index.html) is the eventual index entry, after approval.

## Route and overlap decisions for Opus

- Current articles use `/guides/<slug>/` backed by `public/guides/<slug>/index.html`; retain that convention rather than introduce `/blog/`. Existing navigation already exposes `/guides/`.
- Existing `/guides/live-ama-tips/` covers general preparation/during/after advice. Guide 1 must contribute a small-audience rehearsal, interest check and run sheet, or improve that article instead of duplicating it.
- Existing `/guides/set-a-measurable-ama-goal/` owns measurable AMA goals; link to it rather than repeat its four-session goal framework. Existing `/guides/regular-ama-grow-channel-faster/` owns recurring cadence; avoid growth guarantees.
- Existing `/guides/host-ama-youtube-live/` owns YouTube setup, and `/guides/bring-viewers-on-air-live-ama/` covers callers. New briefs must not imply public video availability from marketing illustrations.
- `/how-it-works/` already describes the workflow. Decide whether an improved page can own the live-Q&A platform intent before adding a competing landing page. `/for-your-audience/` remains the audience perspective; proposed creator hub is organizer-focused.

## Next implementation checklist — pending Opus decisions

1. Refresh the [current MVP handoff and launch gates](research.md#mvp-scope-reconciliation--19-november-handoff), product evidence and sources; approve which briefs become pages, which improve existing pages, and which remain gated. Canonical product plans stay in [backstage](https://github.com/sneat-co/backstage/blob/main/docs/qnastage/PHASED_PLAN.md), not this marketing folder.
2. Approve English copy and truthful CTA behavior; only then translate naturally across current locales (`en`, `es`, `fr`, `de`, `pt-br`, `ru`). Preserve the build's translation guards.
3. Implement selected pages with unique title/description/canonical/social metadata; accurate WebPage or Article and Breadcrumb schema; no invented ratings, events, author credentials, dates, screenshots or claims.
4. Add contextual index, hub and article links; update sitemap only for real approved indexable marketing routes. Review unlisted show privacy separately; do not create an event sitemap from app records.
5. Run existing site tests/build plus targeted link/metadata validation. Inspect real desktop/mobile renders; each screenshot needs an expected-versus-observed sentence. Exercise real CTA/auth/persistence and a second participant, without payments or external costs.
6. Set an honest measurement baseline: Search Console access/indexing, impressions/clicks by page and country if available, consented marketing CTA events if approved, then independently verified activation. No baseline, keyword metrics or rank improvement is established here.

## Boundaries and handoff

These Markdown files live outside `public/`; the current build copies `public/` and generates locale output in `dist/`. No final articles, translations, tracking, dependencies, billing changes, deployment or main merge are authorized by this placeholder task. Main pushes auto-deploy. Keep the reviewed draft branch/worktree for Opus; a push to the draft branch is preservation, not publication or completed SEO delivery.

Verification and exact branch/SHA belong in the handoff message. Recheck this document's source snapshots before implementation; product behavior and competitor offerings can change.
