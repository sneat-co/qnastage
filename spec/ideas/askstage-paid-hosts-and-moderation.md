---
format: https://specscore.md/idea-specification
status: Draft
---
# Idea: AskStage co-hosts and AI-assisted moderation

**Status:** Draft
**Date:** 2026-11-16
**Owner:** alex
**Promotes To:** —
**Supersedes:** —
**Related Ideas:** —

## Problem Statement

How might we let first-time creators and founders run a live Q&A with a co-host (their own, or one found on a freelance site) and use AI-assisted moderation on their live Q&A show, so they do not have to face stage fright, silences, fast-moving questions, and trolls alone?

## Context

Cross-repository relations (backstage Ideas): Extends [askstage-tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md). The root product Idea stays in backstage with the other Sneat product Ideas.

### Product and platform boundaries

AskStage.tv lets creators run live Q&A shows broadcast to their own YouTube, Twitch, or Facebook streams ([askstage-tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md)). Viewers ask and upvote questions on an AskStage show page; the host brings selected callers on air from a backstage queue. Shows are priced per session (€9 to €59 by audience size, identical features at every level, no subscriptions; pilot hosts pay).

Shared platform boundaries apply unchanged:

- **Money movement** (charges, refunds, payouts, tax/VAT) belongs exclusively to the shared payment extension (Paymentus). No money logic lives in AskStage.
- **Scheduling and calendar entries** belong to the shared calendar extension (Calendarius).
- **Video rooms and RTMP broadcast composition** belong to the shared meeting extension (Meetingus, under the Videoroomius program).
- **AI model calls and token metering** go through the platform's existing AI gateway (`aigateway` in `sneat-core-modules`).
- **Nothing here is built, no stored record is defined here, and no public page changes without the founder's approval.**

### Evidence of the problem

Existing demand research in `marketing/complaints/` **of the product repository** (`sneat-co/askstage`; the files exist there and the counts below were checked against them on 2026-11-16) documents the problems solo hosts face during live Q&A and call-in streams:

- **Trolls, lack of vetting, and moderation mistakes** (`marketing/complaints/trolls-screening-moderation.md`, 6 posts, severity 4/5): hosts get trolled on call-in shows, lack a way to vet callers behind a public link, fear channel takedowns from callers yelling slurs, and accidentally ban or time out the wrong viewer when chat moves fast.
- **Questions lost in fast-moving chat** (`marketing/complaints/questions-lost-in-chat.md`, 9 posts, severity 4/5): audience questions scroll away before a solo host sees them, studio tools miss incoming comments, and hosts juggle chat, notes, and overlays at once.
- **Repeated questions** (`marketing/complaints/repeated-questions.md`, 2 posts, severity 2/5): hosts get asked the same question repeatedly during a stream.
- **Unanswered questions harming trust** (`marketing/complaints/unanswered-after-ama.md`, 7 posts, severity 3/5): viewers chase hosts after AMAs when popular questions are missed or skipped.
- **Call-in friction and ignored requests** (`marketing/complaints/guest-tech-friction.md`, 3 posts, severity 3/5; `marketing/complaints/no-way-on-air.md`, 7 posts, severity 4/5): native call-in tools break in common browsers or ignore speaker requests.

**Co-host demand research** (`marketing/scouting/cohost-demand-2026-11-16.md` in the product repository, merged as `sneat-co/askstage#38`; read-only, nobody contacted). It reviewed 21 fear or complaint posts about going live alone, 15 requests for a co-host or moderator, 20 services for hire with published prices, and 12 competitors. What it shows, in its own words where it says so and marked where it is its opinion:

- **Fear of going live alone is common** (21 posts), and people ask in public for a co-host or moderator every week (15 requests, mostly on X). Most asks are for a friend or peer, not for a paid service.
- **The usual community answer is "don't pay, grow mods from your regulars."** The research says this cuts against paid moderation for tiny streamers. Several experts and founders solved the fear by pairing with another person.
- **What people pay today:** freelance human moderators USD 5 to 42 per hour (Fliam, Fiverr, Contra, modwork.io, Reddit); produced webinars with a moderator USD 600 to 1,300 per event (GoTo) or USD 300 to 400 per hour (Zoom). AI co-hosts and moderators cost USD 0 to 20 per month at the low end and up to USD 249.99 per month at the top (ai_licia).
- **No creator AMA or streaming tool among the 12 reviewed sells a human co-host or moderator.** They give roles and tools; you bring the person. Only enterprise webinar vendors sell the person.
- **The research's own opinion (not evidence):** an optional second-person seat that screens the backstage queue "fits the evidence best"; a paid human add-on is "plausible" for experts and founders running a one-off AMA and should be tested with a few pilot hosts first.

No prices, quotes, or market sizes beyond those in that file are used here.

### What exists in the specs today

- AskStage already specifies an approval-first toggle (`R5.20`), a shared moderation review queue (`R5.21`), audience reporting (`R5.22`, `D22`), an action log (`R5.23`), and high-level AI-assisted moderation (`R5.19` — thresholds and appeal details still unspecified) in [ASKSTAGE_PRODUCT_SPEC.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/ASKSTAGE_PRODUCT_SPEC.md).
- Duplicate merging already requires author/booster consent (`R5.17`, later phase for boosts).
- Existing Space/show roles (`D10` in [EXECUTION_REPORT.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/EXECUTION_REPORT.md)): organisers are Space owners or admins; hosts and moderators are contributors (provisionally mapped to Calendarius participant roles in [PHASED_PLAN.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/PHASED_PLAN.md)); callers get a temporary per-show role without Space membership; `Go live` is currently restricted to Space owner/admin until host roles are wired (`SHOW_GO_LIVE_SHEET.md` C-1).
- Show length limit rules (`spec/features/show-length-limit (product repository, sneat-co/askstage#39)`): 2 hours included at every price level, 4 EUR per 30-minute extension up to 4 hours total, a room of 10 connected people for paid shows (that feature is still an open pull request; today's Meetingus room allows 12 connections, `PHASED_PLAN.md`, and this idea changes neither number), room opens 30 minutes before planned start.

## Recommended Direction

Everything below that has not been decided by the founder is a **proposal**.

### 1. Phases

Owner decisions of 2026-11-16 shape this section: **no directory of hosts, no vetted hosts, bring your own co-host first, job posts on freelance sites for those who have no one, and the co-host seat is the first build.**

#### Phase 1 (first build): the co-host seat

1. **The creator brings a co-host.** A friend, a peer, a past guest, or someone hired anywhere. The product does not find, vet, book or pay anyone. The research says most people who want a co-host already name a friend or peer (see Evidence).
2. **The seat itself is the product work:** a show-scoped co-host role (section 2) that gives one named person access to one show's host board and room, and nothing else. Access comes through the show's calendar entry, not through Space membership (section 2).
3. **The founder's own show is the first case:** he runs one or two shows with a co-host of his choice to test the seat as a customer would use it, before any other feature is built.

#### Phase 1b: for creators who have no co-host, a job post on freelance sites

1. **The creator posts a job on a freelance site** such as Upwork, picks a co-host and pays there. Hiring, payment, disputes and reviews stay on that site. The product needs no booking screen and no money code. The product does not pick or recommend any freelancer.
2. **A ready-made job post.** The product offers text the creator can copy: what the show is, what the co-host does (interviews the creator, keeps the pace, runs the question queue, brings callers on air), the length (2 hours included, see the show length limit), the language, and a link to a short guide "how co-hosting on AskStage.tv works". The research found freelance moderators at USD 5 to 42 per hour and an Upwork job post at USD 15 to 20 per hour for a live-training producer; those are what such a post competes with.
3. **Why it is marketing.** Every post names the product and is read by interviewers, podcasters, moderators and presenters. *Hypothesis, not evidence:* count posts made from the template and sign-ups that came from them.
4. **A short "what to look for" list** in the guide (a sample of live work, the language, the time zone, agreeing the briefing time), because the product has no say on the quality of a freelancer the creator picks.
5. **Limits:** the guide and template are new public text and need the founder's word before publishing. Each site has its own terms about naming outside products and contact outside the site; they must be read before the template is published. No site is contacted and no partnership is claimed.

**Promote the co-host at every stage (the founder's direction, 2026-11-16).** Proposal for how:

| Moment | What the creator sees | Needs |
|---|---|---|
| The public site | A guide on running the show together with a co-host (a draft is being written in the sites repository; published only with the founder's word). | Text only. |
| Planning a show | One quiet line: "Prefer not to host alone? Add a co-host." with a way to add one (the seat) and a link to the guide. | A text change in the app. |
| Right after the show profile is created | **A job post ready to copy**, filled from the profile: title and topic, date, time and time zone, length, language, platform, and a link to the show page. One "Copy" button. The product posts nothing anywhere. | A template filled on the client from data the plan already holds. No new stored record, no call to any site. |
| The reminder before the show | "Still hosting alone? There is time to find a co-host," only while the show is far enough away (proposal: 5 days or more). | The shared notifications; no new mechanism. |
| After a show | "How did it go? A co-host can make the next one easier." | A text change in the app. |

Each of these is a line of text, never a blocking step or a pop-up, and it can be dismissed for good. A creator who has a co-host stops seeing it. All of it is public or in-app text and needs the founder's word on the wording.

#### Later, only on evidence

If pilot creators keep asking for help finding a co-host that job posts do not solve, that is a new decision for the founder. Nothing about a directory, a vetted list or hand matching is planned (see "Not Doing").

### 2. Co-host role and permissions

In this document a **co-host** is any second person the creator gives the seat to: a friend, a peer, or someone hired on a freelance site. The product treats them the same. (The file name still says "paid hosts" for history.)

#### Action × Role matrix

In the table below, **"Creator"** means the show owner (Space owner or admin). **"Moderator"** means an existing Space/show moderator (`D10`, `R5.20–R5.23`). **"Co-host"** permissions are a **proposal**.

| Action | Creator (show owner) | Co-host (proposal) | Moderator (`D10` / spec) | Caller |
|---|---|---|---|---|
| See and approve questions | Yes | Yes (default) | Yes | No (sees public approved list only) |
| Hide or remove a question | Yes | Yes (default) | Yes | No |
| Mark question answered | Yes | Yes (default) | No (host production action) | No |
| Pick the next question | Yes | Yes (default) | No (host production action) | No |
| Screen a caller backstage | Yes | Yes (default) | Yes (if delegated) | No |
| Put a caller on air | Yes | Yes (default) | No | No (must accept prompt) |
| Take a caller off air | Yes | Yes (default) | No | Leaves own call only |
| Mute a caller | Yes | Yes (default) | No | Mutes own mic only |
| Remove a caller from this show's room (`D21`) | Yes | Yes (default) | Yes (as delegated) | No |
| Ban a caller beyond this show / Space-wide | Yes | No (needs Creator) | No (escalates to Creator/platform) | No |
| Start the show (`Go live`) | Yes | Needs Creator (or per-show toggle) | No | No |
| End the show | Yes | Needs Creator (or per-show toggle) | No | No |
| Extend the show (costs 4 EUR / 30 min) | Yes | Needs Creator (or explicit per-show toggle) | No | No |
| Change the plan or date | Yes | No (needs Creator) | No | No |
| Cancel the show | Yes | No (needs Creator) | No | No |
| See earnings or payment data | Yes | No (never by default) | No | No |
| Invite others (to Space, staff, or guests) | Yes | No (needs Creator) | No | No |

#### Defaults vs. creator-gated controls (proposal)

- **Default for Co-host:** Full live Q&A production and safety controls (question queue, caller screening backstage, bringing callers on/off air, muting, and removing a disruptive caller from the current show's room under `D21` so trolls cannot linger while the creator is speaking).
- **Requires Creator (or explicit per-show permission):** Starting the show, ending the show, and buying a 4 EUR extension. An outside freelancer must never spend the creator's money or end a broadcast early unless the creator explicitly flips a per-show toggle allowing it.
- **Never granted to Co-host:** Changing the show plan/date, cancelling, viewing earnings/payment records, Space-wide bans, or inviting people into the creator's Space.

#### Access: through the show's `userIDs`, not Space membership (owner decision, 2026-11-16)

- The creator adds the co-host's user ID to the show's calendar entry, `happenings/{showID}.userIDs` (`SHOW_DATING_SHEET.md` D1). That one entry is what gives access to that show's host board and room. The co-host is **not** added to the Space.
- The co-host therefore does not see the creator's other shows, Space members, financial history, or other private Space data (`R10.6`). The show then also appears on the co-host's own calendar, which is useful.
- The seat **ends when the show ends**: the user ID is removed from `userIDs`, or the access check also requires the show not to be over (to be settled in the storage review).
- A co-host must have a Sneat sign-in. How an outsider with no account gets one at the invite step is part of the storage and access review below.
- **Still for the founder's storage and access review before any build:** confirm that being in `happenings/{showID}.userIDs` is enough for the host board, caller backstage and room rules to admit the co-host to this show and nothing else. Nothing here defines a stored record.

### 3. AI-assisted moderation

All AI calls go through the platform's existing AI gateway (`sneat-core-modules` `aigateway`), which enforces model routing and logs per-call token and cost metering (`usage_dbo.go`). Every AI output is advisory; **the show must work cleanly without AI**.

| Feature | Input data | Output | Who sees it | Human must confirm | Failure mode (wrong or unavailable) | Rough cost driver per show |
|---|---|---|---|---|---|---|
| **Grouping duplicate questions** | Submitted question texts for the show (typed questions + confirmed video-question texts) | Suggested duplicate links and a proposed canonical wording | Host and moderators in the queue. **Audience still sees their own question** untouched. | **Votes merge only on a human's confirmation** (and author/booster consent per `R5.17` when boosts apply). | Wrong grouping: human rejects the link. Unavailable: flat queue sorted by votes/newest (`R5.9`). | **To be measured.** Driver: number of questions submitted × question length + clustering passes. |
| **Flagging trolls and abuse** | Incoming question text (plus optional show-local count of prior rejections for that user) | Risk label (abuse, slur, spam, off-topic) + short reason | Host and moderators in review queue. **Asker sees standard "waiting for review"** (`R5.20`), not an AI accusation. | **Flag and hold for a human; never auto-ban.** Human approves, rejects, or removes/bans. | False positive: waits safely for human approval. False negative/unavailable: caught by human approval queue (`R5.20`) and audience report link (`D22`). | **To be measured.** Driver: total question submissions × tokens per classification call. |
| **Suggesting the next question** | Approved unanswered questions, vote counts, topic spread, elapsed time, time left before show limit | Shortlist (e.g., 3–5 next questions) with brief rationale | Co-host and creator on the host dashboard only (never audience). | **Suggestion only.** Host/creator manually picks, prepares, and clicks Go Live (`R6.3`). | Poor suggestion: host ignores it. Unavailable: panel hides and host picks from ranked/unanswered queue (`R5.9`). | **To be measured.** Driver: refresh/turn cycles during live show × active queue size in tokens. |
| **Screening callers** | **Pre-call text answers** (the caller's question + short screening note) and **AskStage conduct history** (prior removals/bans within retention policy) | Brief text risk/readiness note before inviting backstage | Host and moderators backstage. | Human host/moderator decides whether to invite backstage (`D2`) and whether to put on air after human A/V check. | Wrong or unavailable: host/moderator reads question text and screens the caller live backstage as in the MVP. | **To be measured.** Driver: number of caller requests per show × screening text size. |

#### Explicit biometric and camera/voice boundary

**Analysing a caller's camera or voice is strictly out of scope.** Callers are screened on camera and microphone by a human host or moderator backstage (`R6.7`), never by AI. Why: automated analysis of live video or voice for screening involves biometric/special-category personal data, strict consent requirements, and high legal/privacy exposure (consistent with `DEFERRED_FEATURES.md` F057, which defers spoken-content AI moderation).

#### Privacy, retention, and public notice

- **What leaves AskStage:** Only question texts, pre-call screening text, and show topic context needed for the request are sent to the model provider via `aigateway`. Account emails, user IDs, IP addresses, and Space details are not sent in the prompt (same pattern as `VIDEO_QUESTIONS_SHEET.md`).
- **Retention:** Provider calls must run under zero-retention / no-training terms configured on `aigateway`. Our gateway logs usage metadata (product, purpose, model, token counts, cost, Space/user IDs), not raw question words. Any provider exception (such as safety-flagged abuse retention noted in `VIDEO_QUESTIONS_SHEET.md`) must be verified with the provider and listed in the Privacy Notice.
- **Public notice:** Before submitting a question, a caller request, or a topic suggestion or vote (see [askstage-guest-experts-and-audience-topics](askstage-guest-experts-and-audience-topics.md)), the show page must display a clear notice stating that submitted text may be processed by an automated AI moderation provider (linking to the Privacy Notice sub-processor list). **Any text change to a public page requires the founder's explicit approval.**

### 4. Pay and cancellation

**The product books and pays nobody.** The creator and the co-host agree time, pay, cancellation and no-show terms between themselves, or on the freelance site where they met (its terms apply). A friend co-hosting pays nothing.

- **If the co-host does not show up:** the creator is told as usual, runs the show alone, or reschedules the show under the existing cancellation rules (`D13`, `D15`). Nothing here refunds a co-host fee, because the product never took it.
- **If the product ever handled co-host money** (booking, charging, refunds, payouts), all of it would be a contract of Paymentus (`DECISIONS.md` C07, `L26`) and would need its own idea and approval. No refund or compensation terms are proposed here.

#### Money model options

| Option | How money moves | Trade-offs |
|---|---|---|
| **(0) Bring your own co-host, or hire on a freelance site** | The creator pays the co-host directly, or on the freelance site where they hired. The product offers the seat, a job-post template and a guide. | **Pros:** No build beyond the seat; no money code; the freelance site handles protection and disputes; each job post advertises the product. **Cons:** No say on quality; the freelance site's terms limit what a post may say; the product earns nothing from the host fee. |
| **(1) Paymentus charge and payout** | Paymentus charges the creator and pays the co-host. | Needs payout capability (`R9.1`), contractor terms, tax and VAT handling; makes the product responsible for delivery and quality. Not proposed. |

**Proposed default: option (0).** It needs no money code and lets us see whether creators use a co-host at all before anything else is built.


### 5. Cost and the show length limit

From `spec/features/show-length-limit (product repository, sneat-co/askstage#39)`, Daily's confirmed rate is **$0.004 per participant-minute** (plus $0.015/min RTMP streaming).

- **Added video-provider cost of 1 co-host:**
  - **2-hour show (120 min):** `1 × 120 × $0.004 = $0.48` (~€0.45 at 1.07 USD/EUR).
  - **4-hour show (240 min, max with extensions):** `1 × 240 × $0.004 = $0.96` (~€0.90).
  - **30-minute early briefing inside the room** (room opens 30 min before planned time, `nbf = planned − 30 min`): `1 × 30 × $0.004 = $0.12` for the co-host alone (`$0.24` for creator + co-host together).
- **Against the cost rule** (`STORAGE_SHEETS.md` decision 5a, `PHASED_PLAN.md`: a show's running cost stays under 50% of its price; the price at the €9 level is €9, payment fees are not priced): a 5-person streamed show costs `$2.10/hr` (`$4.20` for 2 h); adding 1 co-host makes 6 people, `$2.34/hr` (`$4.68` for 2 h, about €4.37). That is **just under** the ceiling of 50% of €9, which is €4.50, with about €0.13 to spare. It holds only if everyone stays connected for the full 2 hours, and it leaves no room for an extension or for unpriced payment fees, so the margin is thin.
- **Room size:** this idea does not change it. Today's Meetingus room allows 12 connections (`PHASED_PLAN.md`); the show-length-limit proposal (`sneat-co/askstage#39`, still open) sets 10 for paid shows. With 10: **1 creator + 1 co-host + 1 caller on air = 3 seats**, leaving **7 backstage seats** (`1 + 1 + 1 + 7 = 10`). With 12 it would be 9. The figure to use is whichever the show-length-limit feature finally sets.
- **2 hours included and paid extensions:** Unchanged (`2 h` included at every level; `4 EUR` per `30 min` block up to `4 h` total).
- **Who may buy an extension (proposal):** Only the **creator** by default, or the **co-host only if the creator enables a per-show permission toggle** (charging the creator's Paymentus method up to the 4-hour cap).
- **Co-host time vs. show length (proposal):**
  - Briefing up to 30 minutes before planned start can happen inside the AskStage room once `nbf` opens (`$0.24` participant cost for 2 people; does not start the 2-hour show clock, which starts at go-live per `REQ: clock-starts-at-go-live` proposal).
  - Any longer pre-show prep and any post-show debrief should happen **outside** the AskStage room ($0 video cost; End disconnects everyone and live room time counts against the 2-hour limit).

### 6. Effect on per-show pricing and on the pilot

- **Per-show pricing (€9–€59):** Unchanged. Features stay identical across all six audience-size levels (`L16`). The co-host seat adds no charge. Any fee the creator pays a co-host is paid outside the product (section 4).
- **Pilot impact:**
  - Phase 1 runs inside the pilot with **the founder as the first customer**, using a co-host of his choice.
  - **What is learned:** whether a live co-host reduces stage fright and dead air; how co-host and creator controls work together; whether the access through `userIDs` is enough; real prep/show/debrief durations; whether AI duplicate grouping and troll flags help or distract; real AI token cost per show.
  - **What must NOT be promised to pilot creators yet:** a way to find or book a co-host from the product; a directory, reviews, or verified badges (`F069`, `F070`); in-app payouts; or AI moderation features before they are built.

## Alternatives Considered

- **Creators go live alone (status quo):** Fails anxious first-time creators and leaves solo hosts fighting fast chat and trolls alone (`trolls-screening-moderation.md`).
- **A directory or a vetted list of paid hosts, hand-matched or public:** Rejected by the owner on 2026-11-16. It means building supply, vetting and matching before any creator has shown they want a stranger as co-host; the research says most people name a friend or peer.
- **AI voice co-host instead of a human:** Loses human warmth, natural conversation, and editorial judgment, and triggers severe biometric/voice privacy and latency risks. (AI co-hosts for chat exist at USD 0 to 20 per month in the research; a text-only AI helper for the host is the moderation section above.)
- **Building a host marketplace and Paymentus payout rail:** Violates the graveyard lesson not to build heavy supply/payment infrastructure before real buyers pay for the core job.
- **Full AI auto-moderation (auto-ban and auto-merge):** False positives silence legitimate viewers and destroy trust during a live show.

## MVP Scope

**Proposal (not yet approved by the founder). Order of work:**

1. **The co-host seat (first build):** a show-scoped co-host role with the permissions in section 2, reached through the show's `happenings/{showID}.userIDs` and not Space membership, plus the creator toggle for start/end/extend. Needs the storage and access review first.
2. **A copyable job-post template and a short co-hosting guide** for creators with no co-host (freelance sites). Public text: needs the founder's word before publishing.
3. **First AI moderation slice:** Route through `aigateway` with metering; start with **troll/abuse flagging (hold for human review)** and **duplicate question grouping (human-confirmed merge)** behind `R5.20` approval-first moderation, with automatic fallback to manual moderation if AI is off or fails. Next-question suggestion and pre-call text caller screening follow once basic live moderation is proven.

Zero new marketplace UI, zero host list, zero Paymentus code. **Nothing here is built yet, no stored record is defined here, and no public page changes without the founder's approval.**

## Not Doing (and Why)

- **No directory of hosts, public or private** (owner, 2026-11-16) — nothing to build until creators show they want a stranger as co-host.
- **No vetted hosts** (owner, 2026-11-16) — the product does not vet, rate, list or recommend any co-host.
- **No booking, matching or payment of co-hosts in the product** — creators bring their own or hire on a freelance site.
- **No AI auto-ban or auto-merge of question votes** — humans must confirm bans and merges (`R5.17`, `R5.19`) to prevent false-positive harm.
- **No AI analysis of a caller's camera or voice** — out of scope due to consent, biometric, and privacy law (`F057`).
- **No money, escrow, or payout logic in AskStage** — all charges and payouts belong to Paymentus (`DECISIONS.md` C07, `L26`).
- **No public co-host reviews or verified badges** — rejected for launch (`DEFERRED_FEATURES.md` F069, F070).
- **No change to €9–€59 per-show prices, the room size, or the 2h–4h show length limits.**

## Key Assumptions to Validate

| Tier | Assumption | How to validate |
|------|------------|-----------------|
| Must-be-true | Creators afraid to go live alone will bring a co-host to the show (most likely a friend or peer, per the research) | Phase 1 founder test; count pilot shows that use the seat |
| Should-be-true | Some creators with no one to ask will post a job from the template | Count posts made from the template and sign-ups from them (the research found freelance moderators at USD 5 to 42 per hour, and advice on Reddit not to pay small streams) |
| Must-be-true | A co-host plus human-confirmed AI moderation reduces troll/silence risk without slowing the show | Measure live moderation latency, false-positive rate, and creator/co-host feedback in the pilot |
| Should-be-true | Access through `userIDs` keeps the creator's Space private while giving the co-host enough control | Security/access boundary check before build (`R10.6`) |
| Should-be-true | AI moderation costs stay negligible relative to the €9 floor | Measure token usage via `aigateway` on real show question volume |

### Graveyard Stress Test

Checked against [docs/graveyard/README.md](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/README.md) on 2026-11-16. Team hypotheses unless marked; nothing here is observed demand evidence.

1. **Default behaviour:** Creators afraid of going live alone either do not host live Q&As at all, go live alone and struggle with chat/trolls (`marketing/complaints/trolls-screening-moderation.md`, `marketing/complaints/questions-lost-in-chat.md`), or ask a friend to co-host on StreamYard/Zoom and read chat by hand. The co-host research found the same: most public asks are for a friend or peer.
2. **Immediate user advantage (hypothesis):** The creator's own co-host gets a proper seat: access to the question queue and backstage callers without being added to the Space, plus a deduplicated, pre-screened queue. *(Hypothesis.)*
3. **Participation burden:**
   - *Creator:* adds one person to the show, writes a short brief, joins 15–30 min early.
   - *Co-host:* signs in, preps briefly, co-hosts for 2–4 hours; paid or not as agreed with the creator.
   - *Audience:* signs in to ask/vote (unchanged from base AskStage); gets a better-paced show with fewer repeats and less troll disruption.
4. **Graveyard comparison:**
   - [top7for.me](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/top7for-me.md) failed because users would not leave WhatsApp without an immediate payoff. Creators blocked by stage fright or troll fear are not leaving an easy existing flow; they are currently blocked. A creator who already has a willing friend gets the seat for free.
   - [MyTop7.team](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/mytop7-team.md) warns against building heavy verification, payment, and directory systems before proving demand. That is why there is no vetted list, directory or payment here.
5. **Cheapest disproof:** The founder runs 1–2 shows with a co-host of his choice using the seat; then offer the seat to the first 10 pilot creators who book a show. Run AI troll/duplicate flagging on real pilot questions in shadow or human-review mode to measure accuracy and token cost.
6. **Evidence threshold (proposal):**
   - *Go on to the job-post template and guide:* the founder's test shows run smoothly and ≥ 2 of the first 10 pilot creators use the seat.
   - *Park or stop:* 0–1 of the first 10–15 pilot creators use the seat, or creators say they would rather go live alone.

## SpecScore Integration

- **New Features this would create:** TBD at spec time (the co-host seat and its controls, AI moderation integration via `aigateway`, the job-post template and guide).
- **Existing Features affected:** `askstage-tv` (host board, moderation queue, show-page AI notice, roles); `Calendarius` (`happenings/{showID}.userIDs` as the access list); `Meetingus` (co-host room controls).
- **Dependencies:** `askstage-tv`, `videoroomius`, `show-length-limit` reference feature, `aigateway` (`sneat-core-modules`), and the co-host research in `marketing/scouting/cohost-demand-2026-11-16.md` of the product repository.

## Open Questions

Decisions needed from the founder before promotion to a Feature spec:

1. **Money for a co-host**
   - *Context:* Creators bring a co-host or hire one on a freelance site; the product books and pays nobody (section 4).
   - *Options:* (0) Creator and co-host settle it themselves or on the freelance site; (1) Paymentus charges the creator and pays the co-host.
   - *Trade-offs:* (0) needs no money code and each job post advertises the product, but gives no say on quality and no share of the fee; (1) gives one checkout, but needs payouts, tax handling and quality liability.
   - *Default if not decided:* **(0).**

2. **Is access through `happenings/{showID}.userIDs` enough?** (the route is decided, 2026-11-16; this asks for the storage and access review)
   - *Context:* A co-host must run one show without seeing the creator's other shows, plans, or Space members (`R10.6`).
   - *Options:* (a) `userIDs` on the show's calendar entry, removed or ignored after the show; (b) a separate per-show grant record.
   - *Trade-offs:* (a) reuses what the calendar entry already holds and adds no record, but depends on every host-board and room rule honouring it; (b) is more explicit but adds a stored record that needs approval.
   - *Default if not decided:* **(a)**, pending the founder's storage and access review.

3. **Co-host's power to remove and ban callers**
   - *Context:* Trolls on air can threaten the creator's channel (`trolls-screening-moderation.md`).
   - *Options:* (a) Co-host can remove a caller from the current show's room (`D21`), while Space/account-wide bans stay with the Creator; (b) Co-host can both remove and permanently ban from the creator's Space; (c) Co-host can only mute/take off air, Creator must click remove.
   - *Trade-offs:* (a) stops live trolls fast without giving an outsider permanent ban power over the creator's community; (b) risks accidental permanent bans by an outsider; (c) is too slow during a live slur/troll attack.
   - *Default if not decided:* **(a) Remove from current show's room (`D21`) by default**; permanent/Space-wide bans stay with the Creator.


4. **Whether AI moderation is included in every show or only with a co-host**
   - *Context:* `L16` states every price level has identical features, while AI calls have per-question token cost.
   - *Options:* (a) Included on every paid video show (all €9–€59 levels); (b) Included on every show including free text shows (with tight per-show cap); (c) Only when a co-host is booked.
   - *Trade-offs:* (a) honours `L16` and protects solo creators too, adds small token cost per paid show; (b) protects free shows too, increases free-tier AI cost risk; (c) creates feature gating and leaves solo creators unprotected.
   - *Default if not decided:* **(a) Included on every paid video show** (all €9–€59 levels), with a per-show call cap; free text shows stay manual unless tested later.


5. **Which AI moderation features come first**
   - *Context:* Four features are described (troll flagging, duplicate grouping, next-question suggestion, pre-call text caller screening).
   - *Options:* (a) Troll flagging + duplicate grouping first; (b) Troll flagging only first; (c) All four built together.
   - *Trade-offs:* (a) solves the two highest-pain complaints (`trolls-screening-moderation.md`, `repeated-questions.md`) with simple text inputs; (b) smallest scope, misses duplicate fatigue; (c) slows launch and mixes pre-show/live/caller flows.
   - *Default if not decided:* **(a) Troll/abuse flagging + duplicate grouping first.**


6. **Public notice on the show page about AI processing**
   - *Context:* Sending audience question text to a model provider requires clear disclosure, and any public page text change needs the founder's approval.
   - *Options:* (a) Short inline notice above the question box with a link to the Privacy Notice sub-processor list; (b) Required checkbox consent before first question per show; (c) Footer Privacy Notice link only.
   - *Trade-offs:* (a) is visible at the point of submission with minimal friction; (b) strongest explicit consent, adds one click; (c) risks insufficient transparency under GDPR.
   - *Default if not decided:* **(a) Short inline notice above the submission box** (exact wording to be approved by the founder).


7. **Whether a co-host may see the creator's earnings or payment data**
    - *Context:* Creators pay per show (and may later earn from boosts/tickets in P2/P6).
    - *Options:* (a) Never—co-host sees zero payment or earnings numbers; (b) Sees aggregate counts only (questions, callers) after show; (c) Sees full earnings.
    - *Trade-offs:* (a) protects creator financial privacy cleanly; (b) gives helpful non-financial feedback; (c) leaks private business data to a contractor.
    - *Default if not decided:* **(a) Never** (zero payment or earnings visibility).


8. **Who may buy a 30-minute show extension (4 EUR) when a co-host runs the show**
    - *Context:* `REQ: extension` charges 4 EUR per 30-min block up to 4 hours.
    - *Options:* (a) Creator only; (b) Creator by default, or Co-host if Creator switches on a per-show toggle; (c) Co-host always.
    - *Trade-offs:* (a) safest financially, requires creator attention at 10 min left; (b) flexible when creator delegates production, needs one extra toggle; (c) risks unauthorized charges.
    - *Default if not decided:* **(a) Creator only** for Phase 1–2 until a delegation toggle is needed.

---
*This document follows the https://specscore.md/idea-specification*
