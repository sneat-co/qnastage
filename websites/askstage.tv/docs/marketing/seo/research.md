# Research and capability handoff

Status: DRAFT RESEARCH NOTES, not final marketing copy. [Index and journey](README.md). Collected 19 November 2026; source audit and web research were supplied by the coordinating agent. This file records those receipts and their limits rather than claiming a fresh independent browser audit.

Further preparation: [keyword evidence ledger](keyword-research.md), [competitor content samples](competitor-content.md), [source content inventory and candidate bets](content-opportunities.md). Those documents inform editorial choices; this file remains the scope/release map and does not grant new product authority.

## Capability constraints

Product audit snapshot: `sneat-co/askstage` fetched main `03f103938f7b85ebd13d149aeaa4bb540c89da4e`. Links pin that snapshot. Code evidence establishes implementation presence/restrictions, not a completed public journey.

| Area | Evidence reported | Consequence for briefs |
| --- | --- | --- |
| Typed questions, voting, moderation | [handlers.go](https://github.com/sneat-co/askstage/blob/03f103938f7b85ebd13d149aeaa4bb540c89da4e/backend/api4askstage/handlers.go#L22-L92) | Core supported intent; verify real host/audience behavior before claiming activation. |
| Free text shows | [plan labels](https://github.com/sneat-co/askstage/blob/03f103938f7b85ebd13d149aeaa4bb540c89da4e/libs/extensions/askstage/runtime/src/lib/planning/plan-labels.ts#L5-L9), [publish facade](https://github.com/sneat-co/askstage/blob/03f103938f7b85ebd13d149aeaa4bb540c89da4e/backend/facade4askstage/publish.go) | Do not equate organizer plan pricing with viewer charges. |
| Live video | [video_start.go](https://github.com/sneat-co/askstage/blob/03f103938f7b85ebd13d149aeaa4bb540c89da4e/backend/api4askstage/video_start.go#L12-L14) reports founder-test restriction | No general-availability caller/video claim based on homepage illustrations. Prerecorded questions were reported “Coming soon” in the audience template. |
| Organizer purchases | [payments.go](https://github.com/sneat-co/askstage/blob/03f103938f7b85ebd13d149aeaa4bb540c89da4e/backend/purchase4askstage/payments.go#L17-L23) reports TEST payments | Does not establish audience tickets, paid questions, creator payouts or real-money availability. All three monetization commercial briefs stay gated. |
| Planning CTA | Audit reports auth-guarded `/shows/new`; live HTTP 200 observed, rendered/auth/persistence journey not exercised | “Plan a show” and destination are proposals. Verify sign-in/return, saved show and audience flow before choosing final CTA. |
| Marketing conversion | Existing `data-host` dialog says early access not open and collects nothing | Do not count dialog opening as signup, lead or host activation. |
| Unlisted shows | Audit reports only unlisted visibility supported; [show metadata](https://github.com/sneat-co/askstage/blob/03f103938f7b85ebd13d149aeaa4bb540c89da4e/libs/extensions/askstage/runtime/src/lib/brand/show-meta.ts#L48-L75) can index known non-planning shows | Separate privacy review required. No public event sitemap or discovery claim. |
| Analytics | [app no-analytics.ts](https://github.com/sneat-co/askstage/blob/03f103938f7b85ebd13d149aeaa4bb540c89da4e/apps/askstage-app/src/app/no-analytics.ts#L1-L16) suppresses app analytics; marketing GA4 `G-QWV2C59REB` with consent reported | No measured full funnel. Search Console access and keyword metrics have not been established. |

## MVP scope reconciliation — 19 November handoff

The coordinator freshly fetched backstage main `3ecb874eb2f4d8bf9b43f142416d32d6accd5ded`. Baseline sources are the [phased plan](https://github.com/sneat-co/backstage/blob/3ecb874eb2f4d8bf9b43f142416d32d6accd5ded/docs/askstage/PHASED_PLAN.md) and [decision log](https://github.com/sneat-co/backstage/blob/3ecb874eb2f4d8bf9b43f142416d32d6accd5ded/docs/askstage/DECISIONS.md). The active AskStage session (`01a1e5b7-47c7-7333-97d6-ef1424e357b7`) supplied a scope handoff on 19 November; its salient facts are preserved below. The coordinator verified its pinned source artifacts. Newer approved feature/decision documents supersede older narrative readings: use the [approved video-question sheet](https://github.com/sneat-co/backstage/blob/3ecb874eb2f4d8bf9b43f142416d32d6accd5ded/docs/askstage/VIDEO_QUESTIONS_SHEET.md), [current payment feature](https://github.com/sneat-co/backstage/blob/3ecb874eb2f4d8bf9b43f142416d32d6accd5ded/spec/features/askstage-show-payments/README.md) and [required MVP follow-up feature](https://github.com/sneat-co/askstage/blob/149f6f8cb1b2af1b301284987a3f20b875a21a6e/spec/features/private-follow-up-rooms/README.md). Intended scope and source records are not proof of public rollout. These marketing briefs neither approve nor change product scope.

| Scope state | Recorded boundary | SEO consequence |
| --- | --- | --- |
| Intended MVP, current handoff | Creator-funded live show on creator's own channels; viewers ask/vote free; moderated live callers and backstage; reviewed prerecorded video questions/playback subject to provider qualification; required private post-call rooms and thank-you | Structure future content around this scope, while labeling launch evidence pending. Moderator can move selected callers together; designated follow-upper can join; caller sees host-configured or default thank-you. Do not claim all is publicly available. |
| Implemented / restricted source snapshot | Typed question/moderation/vote handlers; live video founder-test restriction; organizer payments TEST only | Use the capability table above; source presence does not establish public rollout or complete activation. |
| Creator commercial terms, intended | Current payment feature covers singles, five-/ten-show packs and weekly/monthly subscriptions | Current feature supersedes old single-show pricing narrative; omit amounts here. Organizer funding does not imply audience payments or creator revenue sharing. |
| Deferred beyond MVP (superseded in part, see below) | Credits/boosts P2; audience tickets P6; no owned audience player or revenue sharing in MVP | Paid-question/ticket commercial pages stay gated; no claim they land with MVP. The 19 November user updates and the referral section below supersede the referral and revenue-share parts. |
| Video scope resolved, launch qualification open | Approved video sheet records six decisions on 15 November; current session includes reviewed prerecorded questions/playback in MVP subject to provider qualification | Older “My reading, to confirm” narrative is not the current scope authority. Earlier Coming soon/founder-test code still limits public availability claims. |
| In-flight evidence reported by active session | Non-production candidate work includes pack/refund rehearsal and private follow-up checks. Bounded real Daily four-participant exercise passed membership/media separation. Broadcast on two independent destinations and replays, actual duration evidence for settlement, alerts/sender verification, remaining acceptance and coordinated production release remain open | This SEO task did not repeat provider/payment exercises. Production paid booking is disabled; no public purchase, full isolation or email-delivery claim. No launch date or “soon” guarantee. |

Organizer route evidence at [app snapshot `149f6f8`](https://github.com/sneat-co/askstage/blob/149f6f8cb1b2af1b301284987a3f20b875a21a6e/apps/askstage-app/src/app/purchases/purchases-page.component.html): empty-team single-show action leads to `/shows/new`; other plans lead to `/shows` to select/set up organizer team. The active session observed signed-out marketing plan links to `/checkout?tier=…&plan=single`, with paid checkout disabled. Neither route evidence nor a bounded provider exercise proves registration-to-paid-show launch. Opus should refresh this reconciliation before content decisions or implementation.

## Referral and affiliate program — 19 November update

The user put the creator referral and affiliate program into the MVP and supplied its terms (session upload, 19 November). The owner's earlier decisions are recorded in the [referral idea at `72c4104`](https://github.com/sneat-co/backstage/blob/72c4104f585e23275098da06380c66a2e02deb39/spec/ideas/askstage-referrals.md), and the shared mechanism in the [attribution draft at `e77965b`](https://github.com/sneat-co/backstage/blob/e77965beff6542936ba02ee04dc11040edc5c2d5/spec/features/videoroomius-referrals/README.md). Current show prices come from [show payments at backstage `3405577`](https://github.com/sneat-co/backstage/blob/3405577ec2e801912a27dbc4bfa5fc5a690ae77c/spec/features/askstage-show-payments/README.md) and match `prices.json`. The owner's program summary is the [GTM plan section at `c438012`](https://github.com/sneat-co/backstage/blob/c4380120d86c0c25911aa23310ba5cc1b6c637df/docs/askstage/ASKSTAGE_GTM_PLAN.md#creator-referrals-affiliates-and-revenue-share) with [MVP gate G19](https://github.com/sneat-co/backstage/blob/c4380120d86c0c25911aa23310ba5cc1b6c637df/docs/askstage/PHASED_PLAN.md) and [decision L28](https://github.com/sneat-co/backstage/blob/c4380120d86c0c25911aa23310ba5cc1b6c637df/docs/askstage/DECISIONS.md), which supersedes B177 in part. That commit is on branch `askstage-referral-seo-source`, not yet merged to main (`3405577`); repoint these links after merge.

| Element | Recorded position | SEO consequence |
| --- | --- | --- |
| Referrers | Creators (with or without paid shows), viewers who refer creators, influencers, agencies, other partners; viewers referring viewers earn nothing (AR-A5, AR-A7, R15) | Page addresses all four; never implies hosting is required |
| Base 1: hosting payments (MVP) | **Decided 19 November (AR-O40):** 25% of what the referred creator pays to host shows, VAT included, including wallet-funded fees; packs and subscriptions per paid show held | €100 paid → €25. Generates commission even when the audience spends nothing |
| Base 2: creator earnings (planned) | **Decided 19 November (AR-O41):** 10% of what the referred creator earns (their payout after VAT and the 80/20 split), 12 months, when paid boosts and tickets launch; funded by AskStage; creator payout preserved; none on a founding first AMA (to reconfirm) | Creator earns €100 → partner €10. Never a percentage of gross audience spending. Planned language until those features launch |
| Window | **12 months on both bases (AR-O40)**, hosting from the first completed paid show, creator earnings start open; attribution lapses without a completed paid show within 12 months, starting point under review (GTM plan) | State as default, not lifetime; no lapse start date in copy until decided |
| Attribution | Pilot links and attribution; last valid link fixed at the creator's first "New show"; no self or mutual referrals | Distinct from commission and payout statements |
| Money states | Owed from the first eligible payment; credited to the one wallet balance once Paymentus can; monthly EUR cash payout at €100 minimum after a 30-day hold (longer hold proposed), identity verification, partner agreement, Paymentus readiness and adviser review | Four separate statements; no "earn now" or "withdraw" wording before verification (MVP gate G19 covers attribution through commission owed only) |
| Open conflict | `spec/ideas/askstage-tv.md` at `c438012` still says "Viewers pay nothing" in the MVP, and the GTM plan places boosts and tickets in later phases, while the user said on 19 November that audience paid questions are in MVP scope | Base 2 stays planned; paid-question pages stay gated until the owner reconciles |
| Referrer reporting | Proposed disclosures only (idea §5); interim gate shows no referred-customer data | No dashboard or per-creator reporting claim |

## Qualitative keyword / intent candidates

No paid keyword tool was used. Volume, CPC, difficulty, ranking, country demand and conversion rates are UNKNOWN. Public searches with US, UK, Ireland, Canada and Australia modifiers were research probes, not localized SERP audits or demand evidence. English discovery is provisional; six-locale query research follows approved content decisions.

| Cluster | Interpretation / risk | Candidate brief |
| --- | --- | --- |
| live Q&A platform / audience question queue | Workflow evaluation; separate organizer and viewer jobs | [Live Q&A workflow](pages/live-qa-platform.md) |
| live Q&A for creators / creator AMA | Audience fit and organizer workflow | [Creator hub](pages/for-creators.md) |
| first live Q&A / small audience | Practical beginner intent; existing generic AMA tips overlap | [Small-audience guide](pages/first-live-qa-small-audience.md) |
| ticketed livestream vs paid questions | Format choice: admission, response, priority and membership differ | [Format guide](pages/ticketed-livestream-vs-paid-questions.md) |
| paid live Q&A | Strong qualitative product relevance, but unavailable/unverified audience monetization | [Gated paid live Q&A](pages/paid-live-qa.md) |
| paid fan questions / get paid to answer | Often asynchronous private answer intent; poor match to a live queue | [Gated paid questions](pages/paid-questions.md) |
| ticketed live events | Admission/access-control intent; not organizer software purchase | [Gated ticketed events](pages/ticketed-live-events.md) |
| video AMA | Mixed crypto/career/general video intent; use supporting vocabulary initially | [Workflow brief](pages/live-qa-platform.md), not a standalone target decision |

## Official competitor / adjacent-product sources

Use these as research inputs, not copy-ready comparison claims. Recheck availability and plan conditions when drafting. Omit fee/ranking/superiority claims without stable direct evidence.

| Source | Research distinction to investigate |
| --- | --- |
| [Q&A With Me home](https://qawith.me/), [live](https://qawith.me/live), [pricing](https://qawith.me/pricing) | Standing inbox/private video answers vs live onstage/clips/ticketed sessions. Confirm current limits before a comparison. |
| [Motion paid AMA](https://www.use.live/solutions/paid-ama-sessions) | Ticketed live AMA and audience-onstage positioning; indexed/direct fee wording conflicted in research, so do not quote a fee. |
| [Brillay written private answers](https://brillay.com/resources/written-answers-instead-of-live-calls-how-paid-private-questions-work), [pricing](https://brillay.com/pricing) | Asynchronous private written answer with reply window; distinct from a live show. |
| [Patreon live setup](https://support.patreon.com/hc/en-us/articles/29638941178893-Live-Set-Up-and-Overview), [ticketed lives FAQ](https://support.patreon.com/hc/en-us/articles/42818545990669-Ticketed-Lives-FAQ) | Membership and ticketed lives differ. Ticketed lives was reported limited beta; never claim Patreon lacks ticketing. |
| [YouTube Super Chat / Super Stickers](https://support.google.com/youtube/answer/9277801) | Paid visibility in chat, subject to eligibility; not a guaranteed answered question. |
| [Eventbrite event setup](https://www.eventbrite.com/help/en-us/articles/551351/how-to-create-an-event/), [ticket sharing controls](https://www.eventbrite.com/help/en-us/articles/308105/how-can-i-prevent-attendees-from-sharing-the-same-ticket/) | Registration/admission plus selected video delivery and attendee access controls; assess separately. |

`ama.is` search snippets described a paid-video service, but direct homepage returned parked/auction content and `/help-center` returned 404 in research. Treat historical positioning as availability-unverified; exclude from active competitor recommendations.

## Technical audit prompts for the later implementation

- Existing [build](../../../build.mjs) derives English pages from `public/`, expands partials, generates six locale versions and enriches sitemap alternates. Docs are outside that public input. Keep this boundary.
- [Existing sitemap](../../../public/sitemap.xml), [robots](../../../public/robots.txt), canonical/hreflang/social metadata and Article/WebPage/Breadcrumb output need route-specific verification when pages actually exist. No deployment/indexing status is asserted by this audit outline.
- Check consent behavior and existing marketing tests; add instrumentation only after approval. App analytics suppression is deliberate and outside this task.
- Report future results with dates and separate draft, indexed, traffic and verified conversion states. Do not claim SEO impact from publishing, a build or a chart without observations.
