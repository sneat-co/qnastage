---
format: https://specscore.md/idea-specification
status: Draft
---
# Idea: AskStage guest experts and audience topics

**Status:** Draft
**Date:** 2026-11-16
**Owner:** alex
**Promotes To:** —
**Supersedes:** —
**Related Ideas:** —

## Problem Statement

How might we let creators collect and vote on audience topics before a show, invite an expert guest to answer them, keep each topic on time during the broadcast, and publish the key answers afterwards?

## Context

Cross-repository relations (backstage Ideas): Extends [askstage-tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md). The root product Idea stays in backstage with the other Sneat product Ideas.

### Product and platform boundaries

AskStage.tv runs live Q&A shows broadcast to the creator's own YouTube, Twitch, or Facebook channels ([askstage-tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md)). Shows are priced per session (€9 to €59 by audience size, identical features at every level, no subscriptions; pilot hosts pay).

Shared platform boundaries apply unchanged:

- **Scheduling and calendar entries** belong to the shared calendar extension (Calendarius).
- **Video rooms, meeting agendas, and timers** belong to the shared meeting extension (`meetingus`, under the Videoroomius program; the README of `sneat-co/meetingus`).
- **Money movement** (charges, refunds, payouts) belongs exclusively to the shared payment extension (Paymentus).
- **Notifications** belong to the platform's shared notifications layer ([shared-notifications](https://github.com/sneat-co/backstage/blob/main/spec/ideas/shared-notifications.md)).
- **Nothing here is built, no stored record is defined here, and no public page changes without the founder's approval.**

### Evidence and prior art

The `marketing/complaints/` files below are in the product repository (`sneat-co/askstage`); they exist there and the post counts and severities were checked against them on 2026-11-16.

- **Guest tech friction** (`marketing/complaints/guest-tech-friction.md` of the product repository, 3 posts, severity 3/5): native call-in tools fail in common browsers (such as Opera and Brave on Twitch Stream Together), forcing workarounds.
- **Questions left unanswered after AMAs** (`marketing/complaints/unanswered-after-ama.md`, 7 posts, severity 3/5): viewers chase hosts afterwards when key topics or popular questions are never reached before the stream ends.
- **Repeated and lost questions** (`marketing/complaints/repeated-questions.md`, 2 posts; `marketing/complaints/questions-lost-in-chat.md`, 9 posts): pre-show structure helps avoid repeated questions and buried chat items.
- **Scouting:** The co-host research (`marketing/scouting/cohost-demand-2026-11-16.md` of the product repository, `sneat-co/askstage#38`) covers going live alone and co-host or moderator services; it does not cover audience topic voting or guest experts, so no demand figure for either is claimed here: **to be filled from scouting research when it exists**. No prices, quotes, or market sizes are invented here.
- **Agendum and Meetingus:**
  - `agendum.app` (`websites/agendum.app/` (`sneat-co/sneat-sites`)) is currently a static "Coming soon" placeholder site describing "agendas for meetings & meetups": build the agenda together before the room fills, timebox items and watch the clock during, capture decisions and follow-ups afterwards, and carry unfinished items forward.
  - `meetingus` (the README of `sneat-co/meetingus`) already contains `agenda4meetingus`, `room_agenda`, and the `<sneat-meeting-agenda>` timer/turn work in progress (also referenced in [committedme-ai-meeting-assistant](https://github.com/sneat-co/backstage/blob/main/spec/ideas/committedme-ai-meeting-assistant.md)), shared by CommittedMe, Agendum, and `sneat.work`.
- **Existing AskStage specs:** Guest invitations (`R7.1–R7.5`, `R7.7`, `R3.5`), backstage 15-minute A/V prep (`R6.7`), broadcast consent (`R7.4`), guest absence rules (`R5.18`), and `D10` ("guests have no staff rights") are in [ASKSTAGE_PRODUCT_SPEC.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/ASKSTAGE_PRODUCT_SPEC.md) and [EXECUTION_REPORT.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/EXECUTION_REPORT.md). Show planning, dating, and publishing for free text shows are specified in [SHOW_RECORD_SHEET.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/SHOW_RECORD_SHEET.md), [SHOW_DATING_SHEET.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/SHOW_DATING_SHEET.md), and [SHOW_PUBLISH_SHEET.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/SHOW_PUBLISH_SHEET.md).

## Recommended Direction

Everything below that has not been decided by the founder is a **proposal**.

### 1. Guest invite and join flow

#### Creator steps

1. Create or open a show in `planning` or `scheduled` state.
2. Generate a guest invite link **bound to this single show** (an invite is never unbound across shows or Spaces; revocable per `R7.1`).
3. Send the link to the guest expert. Pending invitees stay hidden from the public show page until accepted and permitted (`R7.1`).
4. Set or confirm the show date and time through Calendarius (`SHOW_DATING_SHEET.md`).
5. Optionally run a quick pre-day tech check backstage (rehearsal backstage does not consume paid go-live time, `PHASED_PLAN.md` item 7).
6. On show day, meet the guest backstage up to 30 minutes before planned start (`nbf = planned − 30 min` in `spec/features/show-length-limit (product repository, sneat-co/askstage#39)`; `R6.7` notes ~15 minutes early A/V prep) for a short briefing.
7. Press Go live; the accepted guest starts on air by default (or the creator promotes/demotes them between backstage and stage).
8. Take the guest off air when their segment ends, or disconnect everyone when the show ends.

#### Guest steps

1. Open the show-bound invite link.
2. Accept or decline; optionally update display name, photo, and bio on the scoped guest profile (`R7.3`).
3. Give explicit broadcast consent (`R7.4`: live broadcast, plus separate consent if recording/replay/clips are enabled).
4. Before show day, optionally open the backstage test link to verify camera, microphone, and browser compatibility (avoiding `guest-tech-friction.md` issues on live day).
5. On show day, join backstage (up to 30 minutes early), complete the A/V check, and mute any external YouTube/Twitch playback to prevent echo.
6. Go on air when the show starts (or when placed on air by the creator/host).
7. Answer questions (and optionally mark their own answered question done); leave backstage or disconnect when done.

#### Late, no-show, or cancelled guest

- **Late guest:** A published show does not require a confirmed/present guest to start (`R7.2`). The creator goes live on time, takes general questions or holds in the lobby, and brings the guest on air from backstage when they arrive.
- **No-show or cancelled guest:** The creator can run the show alone, invite a replacement by hand with existing invite tools (`R7.7`, `DEFERRED_FEATURES.md` F018: no automated replacement state machine), or cancel before go-live (`D13` full refund). Under `R5.18`, if audience questions target an absent guest, authors may keep, redirect (with consent), or withdraw them.

#### Unpaid vs. paid guests

- **Default:** Guest experts are **unpaid** (`DEFERRED_FEATURES.md` F035 defers guest compensation from launch).
- **Paid guests:** If a creator ever hires and pays a guest expert, that follows the same rule as a co-host: the product books and pays nobody; the creator and the guest settle it themselves or on a freelance site, and any money handled by the product would be a Paymentus contract. See [askstage-paid-hosts-and-moderation](askstage-paid-hosts-and-moderation.md) (Section 4 and Open Question 1) rather than repeating it here.

### 2. Guest permissions

#### Action × Role matrix

**"Creator"** is the show owner (Space owner or admin). **"Co-host"** and **"Moderator"** match [askstage-paid-hosts-and-moderation](askstage-paid-hosts-and-moderation.md). **"Guest Expert"** permissions are a **proposal** respecting `D10` ("guests have no staff rights").

| Action | Creator (show owner) | Co-host (proposal) | Moderator (`D10` / spec) | Guest Expert (proposal) | Caller |
|---|---|---|---|---|---|
| See and approve questions | Yes | Yes | Yes | Sees approved queue only | Public approved list only |
| Hide or remove a question | Yes | Yes | Yes | No | No |
| Mark answered | Yes | Yes | No | Own answer only (proposal) | No |
| Pick the next question | Yes | Yes | No | No | No |
| Screen a caller backstage | Yes | Yes | Yes (if delegated) | No | No |
| Put a caller on air | Yes | Yes | No | No | Accepts prompt only |
| Take a caller off air | Yes | Yes | No | No | Leaves own call only |
| Mute a caller | Yes | Yes | No | Mutes own mic only | Mutes own mic only |
| Remove a caller from this show's room (`D21`) | Yes | Yes | Yes (as delegated) | No | No |
| Ban a caller beyond this show | Yes | No | No | No | No |
| Start the show (`Go live`) | Yes | Needs Creator / toggle | No | No | No |
| End the show | Yes | Needs Creator / toggle | No | No | No |
| Extend the show (4 EUR / 30 min) | Yes | Needs Creator / toggle | No | No | No |
| Change the plan or date | Yes | No | No | No | No |
| Cancel the show | Yes | No | No | No | No |
| See earnings or payment data | Yes | No | No | No | No |
| Invite others (Space, staff, guests) | Yes | No | No | No | No |
| On air by default at go-live | Yes | Yes | No (backstage/off-air) | **Yes (default)** | No (queued backstage) |

#### How a guest expert differs from a caller and from a co-host

- **Guest expert vs. caller:** A caller waits in the audience queue, gets a 30-second prompt (`D2`), speaks for ~2 minutes (`R6.5`), and loses room access when removed (`D21`). A guest expert is pre-invited via a show-bound link, prepares backstage early (`R6.7`), is **on air by default** for the show or their segment, and can view the live question queue.
- **Guest expert vs. co-host:** A co-host runs production and moderation (approving/picking questions, screening and managing callers). A guest expert is there to answer questions and has **zero moderation, caller-removal, or show-control authority**.

### 3. Topic suggestion and voting before a show

- **Where the audience does it (proposal):**
  1. On a **planned or scheduled show's public page** that has no fixed topic yet ("help pick the topic for this show").
  2. On a **standing "What should the next show be about?" board** on the creator's public profile / Space page so topic demand collects continuously between shows.
- **Who may suggest and vote (proposal):**
  - Signed-in Sneat user accounts (`D9`, `R5.4`, `F011`), to prevent ballot-stuffing and tie voters to notifications cleanly. (Whether anonymous/unregistered clicks should be allowed for low friction is Open Question 2.)
  - **One upvote per person per topic**; no downvotes (`R5.10` rule).
  - **Abuse limits (proposal):** at most 3 active topic suggestions per user per board/show (mirroring `D20`), length cap (e.g., 100–300 characters), rate limit (1 action/sec), and a report link on every topic (`D22`).
- **What the creator sees:** Topics ranked by upvote count (and newest), unique voter count, and any sub-questions submitted under each topic.
- **Moderation of topics:** Uses the same `R5.20` approval-first toggle and the AI moderation features from [askstage-paid-hosts-and-moderation](askstage-paid-hosts-and-moderation.md) (flagging trolls/abuse for human review and suggesting duplicate topic merges only on human confirmation; the suggester still sees their own topic until merged). Topic text goes to the same model provider as questions, so the public AI-processing notice in that document (section 3, "Privacy, retention, and public notice") **also covers topic suggestions and votes**, on the topic board and on a show's topic page.
- **Closing a vote:** The creator closes voting manually when selecting a topic (or voting locks automatically once the linked show publishes or goes live).

### 4. How a topic turns into a scheduled show

#### Step-by-step flow (proposal)

1. Creator picks the winning topic from the standing board or open-topic show.
2. A show record is created in `planning` state with the winning topic as its `title`, and the top upvoted sub-questions carried in as initial queued questions or agenda items.
3. Optionally, the creator generates a show-bound invite link for an expert guest on that topic.
4. Creator sets the date and time through Calendarius (`SHOW_DATING_SHEET.md` — creates `happenings/{showID}` in the same transaction).
5. People who voted for that topic are notified through the platform's shared notifications ([shared-notifications](https://github.com/sneat-co/backstage/blob/main/spec/ideas/shared-notifications.md)), **only if they explicitly consented to notifications** (respecting quiet hours and opt-out).
6. Once the show is published (`SHOW_PUBLISH_SHEET.md`), the show's public page replaces the pre-show topic voting page (with a redirect from the topic entry to `askstage.tv/<code>`).

#### What exists today vs. what is new

| Step | Status today | Source |
|---|---|---|
| Create a show in `planning` state with `title`, `description` (agenda), and short `code` | **Exists in spec (partially built)** | `SHOW_RECORD_SHEET.md` (Sheet 1a, approved) |
| Set/change show date in one transaction with Calendarius (`happenings/{showID}`) | **Exists in spec (approved, unbuilt)** | `SHOW_DATING_SHEET.md` (Sheet 1b, approved) |
| Publish free text show (`SHOW_PUBLISH_SHEET.md`) and go live (`SHOW_GO_LIVE_SHEET.md`) | **Exists in spec (free text approved; paid video draft)** | `SHOW_PUBLISH_SHEET.md`, `drafts/SHOW_VIDEO_PUBLISH_DRAFT.md` (blocked on Paymentus gate `G5`) |
| Guest invite link + broadcast consent | **Exists in spec (MVP/P1)** | `ASKSTAGE_PRODUCT_SPEC.md` `R7.1–R7.4`, `consentstore4meetingus` |
| Shared notifications engine | **Partial (in host `sneat-go/pkg/notificator`; extension contract & `sneat-notify` are Draft)** | `spec/ideas/shared-notifications.md` |
| Standing topic board + pre-show topic voting | **New** | Not in any AskStage sheet yet |
| Promoting winning topic + top sub-questions into a `planning` show + redirect | **New** | Not in any AskStage sheet yet |
| Topic-voter opt-in notification trigger | **New** | Depends on `shared-notifications` contract + consent |
| Guest expert default on-air / own-answer role | **New** | Extends `D10` / `PHASED_PLAN.md` |

### 5. Agendum integration

Agendum (`agendum.app`, `websites/agendum.app/` (`sneat-co/sneat-sites`)) is an upcoming Sneat app for "agendas for meetings & meetups": participants build the agenda before, keep to time boxes during, and leave with decisions written down afterwards.

#### Three integration options

| Dimension | (A) Embed Agendum inside AskStage | (B) Link to Agendum (separate site) | (C) Share a data model in `meetingus` |
|---|---|---|---|
| **Effort** | High — requires building Agendum app runtime + embed/iframe auth first (today `agendum.app` is static HTML only). | Low — a link out to an Agendum page or simple standalone poll/notes page once Agendum exists. | Medium — extend existing `agenda4meetingus` in `meetingus` (the README of `sneat-co/meetingus`); AskStage and Agendum render their own UIs over it. |
| **User experience** | Embedded widget inside show page; risks iframe sizing/mobile friction. | Leaves AskStage.tv for another site and UI; breaks single-page show flow. | Seamless native AskStage UI before, during, and after the show. |
| **Sign-in and identity** | Needs cross-origin session/cookie or token handoff between two domains. | Separate sign-in or shared Sneat account across two origins. | Same AskStage / Sneat session; no cross-site handoff. |
| **Data ownership** | Agendum owns agenda/vote records; AskStage queries or embeds them. | Agendum owns agenda records; AskStage owns show/question records separately. | `meetingus` owns shared agenda/timer/outcome records; AskStage owns show/question/boost state. |
| **Brand** | Exposes Agendum UI/brand inside AskStage show pages. | Two distinct brands (`askstage.tv` and `agendum.app`). | AskStage keeps its own creator/audience brand; Agendum keeps its own brand for meetings/meetups. |
| **Risk** | Blocks AskStage guest/topic work on an unbuilt Agendum web app; iframe fragility. | Voter drop-off between sites; split state between topics and live questions. | Needs careful schema coordination between CommittedMe, Agendum, and AskStage (`C20` `meetingus` consolidation still underway). |
| **If Agendum changes** | Embed UI or auth contract breaks AskStage pages directly. | Link format or external UX drifts from AskStage shows. | Shared `meetingus` contract evolves with regression tests across consumers; AskStage UI stays insulated. |

#### Recommendation (proposal)

**Target Option (C) — share a data model in `meetingus` — with Option (B) (or a lightweight native link/poll) as the cheap first step.**

- *Why:* `meetingus` already has `agenda4meetingus`, `room_agenda`, and `<sneat-meeting-agenda>` (`committedme-ai-meeting-assistant.md`, the README of `sneat-co/meetingus`), while `agendum.app` today is only a static placeholder HTML page (`websites/agendum.app/` (`sneat-co/sneat-sites`)). Sharing the `meetingus` agenda model avoids building two separate topic/timer engines, keeps AskStage's UX on one domain, and lets Agendum consume the same core later.
- *What must be true for Option (C):* The shared `meetingus` agenda model must grow to carry:
  1. **Votes / upvotes** per agenda item (today it holds title, owner, and duration only).
  2. **Public / audience access and submissions** (not restricted to Space/group members).
  3. An **"answer" or outcome note** attached to each item (mirroring Agendum's "decisions written down" and CommittedMe's structured summary).

#### The three moments

1. **Before (topics and votes):** Audience suggests and upvotes agenda topics on the topic board or open show page; the creator selects topics and assigns planned durations (time boxes) before go-live.
2. **During (time boxes on the host board):** The host production dashboard shows the `meetingus` topic timer (**"N minutes left on this topic"**) beside the queued questions, keeping the conversation moving so all promised topics fit inside the 2-hour included show length limit (`spec/features/show-length-limit (product repository, sneat-co/askstage#39)`).
3. **After (key answers written down and published):**
   - *Who writes them (proposal):* Either the creator/guest types a concise 2–4 line summary per discussed topic/question, or **AI drafts the summary from the show with mandatory human approval** by the creator (and optionally guest) before publishing—never show unapproved AI output to the public (matching `committedme-ai-meeting-assistant.md`; note `DEFERRED_FEATURES.md` F027/F060 defer automatic AI recaps/full transcription from the base MVP, so manual notes come first and any AI draft is an opt-in follow-up with explicit consent).
   - *Where they live (proposal):* Published on AskStage's permanent show and question archive URLs (`R8.6`), backed by the shared `meetingus` agenda-outcome record if Option (C) is adopted.

**Storage notice:** **Any stored record is NOT defined here.** The storage layout for topic boards, votes, agenda items, and written answers must be presented to the founder in storage sheets and approved before any build.

### 6. Cost and the show length limit

From `spec/features/show-length-limit (product repository, sneat-co/askstage#39)`, Daily's confirmed rate is **$0.004 per participant-minute**.

- **Added video-provider cost of 1 guest expert:**
  - **2-hour show (120 min):** `1 × 120 × $0.004 = $0.48` (~€0.45 at 1.07 USD/EUR).
  - **4-hour show (240 min):** `1 × 240 × $0.004 = $0.96` (~€0.90).
  - **15-minute backstage A/V prep (`R6.7`):** `+$0.06` (`1 × 15 × $0.004`).
  - If **both** a co-host and a guest expert join: `2 × 120 × $0.004 = $0.96` for 2 hours, or `$1.92` for 4 hours.
- **Room size:** this idea does not change it. Today's Meetingus room allows 12 connections (`PHASED_PLAN.md`); the show-length-limit proposal (`sneat-co/askstage#39`, still open) sets 10 for paid shows. With 10, **1 creator + 1 guest expert + 1 caller on air = 3 seats**, **7 backstage seats** remain (`1 + 1 + 1 + 7 = 10`). If a co-host is also present, **6 backstage seats** remain (`1 + 1 + 1 + 1 + 6 = 10`). With a 12-connection room it would be 9 and 8; use whatever the show-length-limit feature finally sets.
- **Time boxes protect the 2-hour limit:** Displaying "N minutes left on this topic" on the host board helps the creator and guest cover the planned agenda inside the included 2 hours, reducing unplanned €4 / 30-minute extensions and preventing `unanswered-after-ama.md` complaints.

## Alternatives Considered

- **External polls (X, YouTube Community, Telegram) + manual DM links (status quo):** Loses voter opt-in notifications when the show books, loses attached sub-questions, and has no live time-box timer or written answer archive.
- **Building a separate AskStage-only agenda & timer engine:** Duplicates `agenda4meetingus` and the meeting clock already being consolidated in `meetingus`.
- **Treating guest experts as regular audience callers:** Fails because callers have a ~2-minute timer (`R6.5`), wait in the audience queue, cannot enter backstage early (`R6.7`), and cannot stay on air for the whole show.
- **Launching by embedding `agendum.app`:** Blocked today because `agendum.app` is a static HTML placeholder with no app runtime.

## MVP Scope

**Proposal (not yet approved by the founder):**

### What can be tried in the pilot by hand without building

1. **Topic poll by link:** Pilot creators post a simple poll link (or use a free text-only AskStage planning/scheduled show from `SHOW_PUBLISH_SHEET.md` where viewers submit and upvote topics as questions) to pick the next show's topic by hand.
2. **Guest joining as an on-air caller/participant:** In early pilot shows, an expert guest joins via the existing backstage/stage path and stays on air with the creator without building dedicated guest-only UI, topic-to-show conversion, or timers.
3. **Manual written takeaways:** After the show, the creator writes 3–5 key answers on the show page by hand.

### Effect on per-show pricing and pilot

- **Per-show pricing (€9–€59):** Inviting a guest expert **does not change the creator's price level** (same features at every level, `L16`).
- **Pre-show topic voting pricing (proposal):** **Free** for creators and audience so it drives demand into €9–€59 paid video shows (alternative options are in Open Questions).
- **Nothing here is built yet, no stored record is defined here, and no public page changes without the founder's approval.**

## Not Doing (and Why)

- **No separate guest payment/payout logic** — if guests are ever paid, reuse the money model decision in [askstage-paid-hosts-and-moderation](askstage-paid-hosts-and-moderation.md) (`F035` defers guest compensation for launch).
- **No automated guest cancellation/replacement state machine** — `DEFERRED_FEATURES.md` F018 keeps manual replacement with existing invite tools.
- **No embedding of Agendum while `agendum.app` is a static placeholder** (`websites/agendum.app/` (`sneat-co/sneat-sites`)).
- **No stored record definitions here** — any storage layout must be shown to the founder and approved before building (`DECISIONS.md` C05).
- **No unapproved AI recaps or auto-published summaries** — automatic recaps/full transcription are deferred in the base spec (`F027`, `F060`), and any future AI draft requires human approval.
- **No change to the room size, 2h–4h show length limits, or €9–€59 pricing tiers.**

## Key Assumptions to Validate

| Tier | Assumption | How to validate |
|------|------------|-----------------|
| Must-be-true | Creators will share an AskStage topic board instead of only polling on X/YouTube/Telegram | Pilot test with 5 creators running topic polls by link |
| Must-be-true | Topic voters convert into live show attendees or question submitters when notified | Track voter-to-attendee rate in pilot shows |
| Should-be-true | Pre-day backstage check + show-bound guest link eliminates guest tech drop-offs (`guest-tech-friction.md`) | Run 2–3 pilot guest shows and record setup issues |
| Should-be-true | Topic time boxes help creators finish inside the 2-hour included limit | Compare overrun rate on timed vs. untimed pilot shows |
| Might-be-true | Audiences read and share written key answers published after the show | Track post-show page views on manual takeaways |

### Graveyard Stress Test

Checked against [docs/graveyard/README.md](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/README.md) on 2026-11-16. Team hypotheses unless marked; nothing here is observed demand evidence.

1. **Default behaviour:** Creators poll their audience in X/YouTube/Telegram comments to pick topics, DM guests an external call link, run the show without per-topic timers, and leave viewers without a written summary afterwards (`marketing/complaints/unanswered-after-ama.md`).
2. **Immediate user advantage (hypothesis):** For the creator, topic voting validates demand before paying €9–€59 for a show and brings pre-collected sub-questions straight into the queue; a show-bound guest link + backstage check removes browser call-in headaches (`marketing/complaints/guest-tech-friction.md`); time boxes keep the show inside 2 hours. For voters, their vote shapes an upcoming show and gets them notified when it is booked. *(Hypothesis, not yet observed evidence.)*
3. **Participation burden:**
   - *Audience:* submits or upvotes a topic (and opts into a notice); receives a show tailored to their vote plus written answers afterwards.
   - *Guest expert:* clicks one show-bound link, checks A/V backstage, answers curated questions for 1–2 hours; gets exposure and a linkable answer archive without running moderation.
   - *Creator:* shares the topic board, picks a winner, sends one guest link, and approves takeaways; gets higher confidence that an audience will show up.
4. **Graveyard comparison:**
   - [top7for.me](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/top7for-me.md) failed because participants did work to build data for someone else with no immediate reason to leave WhatsApp. Here, voters are shaping a live show with a creator/guest they follow and get notified when *their* topic goes live. Still, if creators find YouTube/X polls "good enough", they may ignore a separate topic board.
   - [MyTop7.team](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/mytop7-team.md) warns against heavy sign-up friction before value. Requiring full account creation just to click "+1" on a topic before a show exists risks low vote counts.
5. **Cheapest disproof:** Before building any topic-board or Agendum code: ask 5 pilot creators to post a manual topic-vote link (or free text AskStage page) for their next show, run 2 guest-expert shows using the existing caller/stage path, and publish manual written takeaways. Measure organic votes and voter attendance without personal chasing.
6. **Evidence threshold (proposal):**
   - *Proceed to build topic board & show conversion:* ≥ 3 of 5 pilot creators get ≥ 15 organic topic votes and ≥ 1 topic turns into a held show with voters attending.
   - *Proceed to `meetingus` / Agendum shared model:* creators and guests actively use manual time boxes and publish written answers in ≥ 50% of guest shows.
   - *Park or stop:* fewer than 1 in 5 pilot creators share the topic poll (preferring X/YouTube polls), average < 5 votes per board, or zero voter-to-show conversion.

## SpecScore Integration

- **New Features this would create:** TBD at spec time (topic board and topic-to-show conversion, guest expert role/permissions, `meetingus` agenda extensions for votes/public access/written answers, post-show answer archive).
- **Existing Features affected:** `askstage-tv`, `meetingus` (`agenda4meetingus` and room timer), `Calendarius` (`SHOW_DATING_SHEET.md`), `Invitus` (show-bound guest invites), `shared-notifications`, `agendum` (`agendum.app`).
- **Dependencies:** `askstage-tv`, [askstage-paid-hosts-and-moderation](askstage-paid-hosts-and-moderation.md) (paid-guest money model and AI moderation), [shared-notifications](https://github.com/sneat-co/backstage/blob/main/spec/ideas/shared-notifications.md), `videoroomius`, `show-length-limit` reference feature, and pending scouting research in `marketing/scouting/`.

## Open Questions

Decisions needed from the founder before promotion to a Feature spec:

1. **Agendum integration path: embed, link, or share a data model**
   - *Context:* Agendum (`agendum.app`) is currently a static placeholder site, while `meetingus` already holds `agenda4meetingus` and the meeting clock.
   - *Options:* (A) Embed Agendum inside AskStage show pages; (B) Link out to Agendum; (C) Share a data model in `meetingus` (with (B) or a lightweight link as the cheap first step).
   - *Trade-offs:* (A) blocks on an unbuilt Agendum app and adds iframe/auth friction; (B) is cheap to try, but splits UX and sign-in across two domains; (C) reuses `meetingus` cleanly with seamless AskStage UX, but requires extending `meetingus` for votes, public audiences, and answer notes.
   - *Default if not decided:* **(C) Share a data model in `meetingus` as the direction, starting with a cheap manual/link step in the pilot.**

2. **Whether topic voting needs sign-in**
   - *Context:* `MyTop7.team` warns against friction before value, while `D9`/`F011` require Sneat accounts for AskStage questions and abuse control.
   - *Options:* (a) Full Sneat sign-in required to suggest and vote; (b) Sign-in required to suggest a topic or request notifications, lightweight rate-limited upvoting allowed without full sign-in; (c) Fully accountless for both.
   - *Trade-offs:* (a) stops duplicate votes and ties voters to notifications cleanly, but lowers casual vote counts; (b) maximizes vote volume while guarding submissions, but weakens one-vote-per-person guarantees; (c) high spam/brigading risk.
   - *Default if not decided:* **(a) Sneat sign-in required**, tested in the pilot to see if sign-in blocks votes.

3. **Standing topic board per creator vs. per-show only**
   - *Context:* Creators may want an always-open backlog of ideas or only vote on a specific planned show.
   - *Options:* (a) Both: a standing board per creator plus per-planned-show topic voting; (b) Per-planned-show only; (c) Standing board per creator only.
   - *Trade-offs:* (a) covers both continuous demand capture and one-off show prep, slightly more surface area; (b) simpler, but loses ideas between shows; (c) harder when a specific date is already booked without a topic.
   - *Default if not decided:* **(a) Standing board per creator + optional per-planned-show topic vote.**

4. **Whether topic voters are notified when a topic becomes a scheduled show**
   - *Context:* Notifying voters brings them back to the live show, using `shared-notifications`, and requires explicit consent.
   - *Options:* (a) Notify voters who opt in at vote time via `shared-notifications`; (b) Email-only opt-in; (c) No automatic notification—creator announces on their own channel.
   - *Trade-offs:* (a) drives live attendance automatically when `shared-notifications` is ready; (b) works earlier via email, misses Telegram/in-app preferences; (c) avoids notification work and consent tracking, loses return loop.
   - *Default if not decided:* **(a) Yes, with explicit opt-in consent** via `shared-notifications`.

5. **Paid guests**
   - *Context:* Some creators may want to pay an expert guest to appear, though `F035` defers guest compensation.
   - *Options:* (a) Unpaid guests only at launch; (b) Allow paid guests using the exact money model chosen in [askstage-paid-hosts-and-moderation](askstage-paid-hosts-and-moderation.md) (the creator and guest settle it themselves or on a freelance site; Paymentus only if the product ever handles the money); (c) Build a dedicated paid-guest booking flow now.
   - *Trade-offs:* (a) zero payment/tax scope, matches `F035`; (b) keeps one rule for all paid talent when needed; (c) duplicates Idea 1 and blocks on Paymentus payouts.
   - *Default if not decided:* **(a) Unpaid guests only at launch**; if paid guests are added later, follow Idea 1's money model.

6. **Who owns the written answers and where they are published**
   - *Context:* Key answers written down after the show create lasting value for the creator, guest, and audience.
   - *Options:* (a) Creator/Space owns them and publishes them on AskStage permanent show/question URLs (`R8.6`), backed by the shared `meetingus` record; (b) Co-owned with the guest, requiring guest sign-off before publishing; (c) Published primarily on `agendum.app`.
   - *Trade-offs:* (a) clear single ownership and keeps SEO/archive traffic on AskStage; (b) safer for sensitive guest experts, risks answers sitting unpublished if a guest forgets to approve; (c) splits AskStage show history onto another site.
   - *Default if not decided:* **(a) Creator/Space owns and publishes on AskStage permanent URLs** (with guest able to review/request edits).

7. **Whether Agendum is its own product with its own brand at launch or a feature surface**
   - *Context:* `agendum.app` already exists as a placeholder site ("agendas for meetings & meetups") while AskStage and CommittedMe need agenda features now.
   - *Options:* (a) Keep Agendum as its own product brand for meetings/meetups while sharing the `meetingus` backend model; (b) Treat Agendum strictly as a feature surface inside AskStage/CommittedMe at launch and defer standalone `agendum.app`; (c) Retire `agendum.app` permanently.
   - *Trade-offs:* (a) preserves the standalone meetup brand without blocking AskStage if `meetingus` holds the core model; (b) focuses engineering on revenue products first; (c) gives up the standalone meetings/meetups brand.
   - *Default if not decided:* **(b) Feature surface in AskStage/CommittedMe first over shared `meetingus`**, keeping `agendum.app` parked until standalone demand is tested.

8. **Guest's on-air and queue rights**
   - *Context:* Guest experts differ from 2-minute callers and from co-hosts (`D10`).
   - *Options:* (a) On air by default at go-live, sees approved queue, can mark their own answer done; (b) Starts backstage until creator puts them on air, can mark own answer done; (c) On air by default, read-only queue (only host/creator marks answered).
   - *Trade-offs:* (a) smooth start for a main guest and reduces host clicks; (b) safer if guest joins late/unready, adds one host step; (c) prevents accidental question closing by a guest.
   - *Default if not decided:* **(a) On air by default at go-live, sees approved queue, may mark own answer done.**

9. **Whether pre-show topic voting is free**
   - *Context:* AskStage charges €9–€59 per video show (`L16`), while free text shows exist (`SHOW_PUBLISH_SHEET.md`).
   - *Options:* (a) Always free for creators (acts as a funnel into paid video shows); (b) Free up to an active-board limit (e.g., 1 standing board per Space); (c) Only included with a prepaid show deposit.
   - *Trade-offs:* (a) lowest friction to test topic validation before paying; (b) bounds abuse/storage while staying free; (c) kills the "validate demand before paying" value.
   - *Default if not decided:* **(a) Free** (subject to existing per-Space anti-spam caps).

---
*This document follows the https://specscore.md/idea-specification*
