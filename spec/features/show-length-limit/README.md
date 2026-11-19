---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Show length limit for paid video shows

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

Paid video shows include 600 to 3,600 in-room person-minutes per show according to audience bracket (decision L31). The separate elapsed-time rules below specify a hard length limit: 2 hours included at every price level, optional paid extensions up to 4 hours of live time, host warnings and a 2-minute wrap-up, and the same limits enforced at the video provider so a forgotten room cannot run away. The planning screen is capped to match. The loss per show is bounded: the typical show is profitable, and the unextended 9 EUR show can cost more than it earned (with recording on, a once-extended one can too).

## Problem

Paid video shows run in a room at a video provider (Daily.co). The provider bills per participant-minute, plus per-minute streaming and per-minute recording. It has no hard spending cap that we found (none found; to be confirmed with the provider). A show sold for 9 EUR and left running costs more than it earned, so the room, stream and recording each need a hard, product-owned bound.

Today the product has no video room code and no length limit of any kind. The planning screen's length dropdown offers 15 to 240 minutes for every level; the date routes accept a planned length of up to a week (10,080 minutes), so a show can carry a length the dropdown never offers.

Figures below come from `spec/research/askstage-host-hosted-video-2026-11.md` (strategy repository). Confidence marks follow the report: CONFIRMED = read in a source the report fetched; NOT CONFIRMED = could not verify; MY INFERENCE = reasoning, not read.

### Cost per hour

Daily list rates, read from the pricing page on 2026-11-16 (CONFIRMED): $0.004 per participant-minute, $0.015 per streaming (RTMP) encoded minute, $0.01349 per recorded minute plus $0.003 per minute of storage. Assumptions: 60 minutes of show, everyone connected all 60 minutes, the free 10,000 monthly minutes ignored.

| Room | Calls only | With streaming | With streaming and recording |
|---|---|---|---|
| 5 people (host, 1 on air, 3 backstage) | $1.20 | $2.10 | $2.91 ($3.09 with storage) |
| 10 people (host, 1, 8 backstage) | $2.40 | $3.30 | $4.11 ($4.29) |
| 20 people | $4.80 | $5.70 | $6.51 ($6.69) |

Reasoning per cell (5 people): participants = 5 × 60 × $0.004 = $1.20. Streaming = 60 × $0.015 = $0.90, so calls + streaming = $2.10. Recording = 60 × $0.01349 ≈ $0.81, so calls + streaming + recording = $2.91; storage adds 60 × $0.003 = $0.18, giving $3.09. The 10- and 20-person rows scale the participant term and keep the same $0.90 streaming and $0.81 recording terms.

### Forgotten rooms

2 participants, streaming on, no recording (MY INFERENCE arithmetic on the CONFIRMED rates above):

| Case | Cost |
|---|---|
| 24 h, 2 connected, streaming on, no cap | Participants 2 × 1,440 × $0.004 = $11.52; streaming 1,440 × $0.015 = $21.60. Total **$33.12**. |
| 30 days, same | Participants 2 × 1,440 × 30 × $0.004 = $345.60; streaming 1,440 × 30 × $0.015 = $648.00. Total **$993.60**. |
| Same, stream stopped by its own maximum at 3 h | Streaming 180 × $0.015 = $2.70; participants unchanged. **$14.22 per day**; **$348.30 per 30 days** if only one stream session runs. |
| Nobody connected | Participants 0. **$0**. |

Notes from the report: an empty room bills $0 (CONFIRMED, a 2019 provider blog post). Whether streaming keeps billing with nobody connected is NOT CONFIRMED — an open question for the provider.

### Margin at the lowest price

Net per 9 EUR show after payment fees ≈ 8.50 EUR. This is an assumption; the payment-fee figure is not yet confirmed. At ≈ 1.07 USD per EUR.

Typical case — 5 people, on time, no recording, 2 h live plus the 2-minute wrap-up (122 minutes): participants 5 × 122 × $0.004 = $2.44; streaming 122 × $0.015 = $1.83; total **$4.27 ≈ 3.99 EUR**, leaving ≈ 4.51 EUR of the net.

Worst legitimate show — 10 people, the full 90-minute pre-live, streaming on, and the whole live time plus the 2-minute wrap-up. Participants bill for the room's whole time (pre-live plus live plus wrap-up); streaming and recording bill from go-live through the wrap-up. Each extension adds 30 minutes of live time and 4 EUR gross; an extension's own payment fee is not confirmed, so its net is up to 4 EUR less than gross.

| Extensions | Gross | No recording | With recording |
|---|---|---|---|
| 0 | 9 EUR | $10.31 ≈ 9.64 EUR | $12.32 ≈ 11.51 EUR |
| 1 | 13 EUR | $11.96 ≈ 11.18 EUR | $14.47 ≈ 13.52 EUR |
| 2 | 17 EUR | $13.61 ≈ 12.72 EUR | $16.61 ≈ 15.52 EUR |
| 3 | 21 EUR | $15.26 ≈ 14.26 EUR | $18.76 ≈ 17.53 EUR |
| 4 | 25 EUR | $16.91 ≈ 15.80 EUR | $20.90 ≈ 19.53 EUR |

Per row: participants 10 × (90 + live + 2) × $0.004; streaming (live + 2) × $0.015; recording, when on, (live + 2) × $0.01649; live is 120 + 30 × extensions.

The loss per show is bounded, not zero: the room, stream and recording each have a hard bound, so no show can run away. Without recording, only the unextended 9 EUR show with 10 people costs more than its gross (and its net). With recording, the unextended and once-extended 9 EUR shows cost more than their gross, and the twice-extended one costs about its net; three and four extensions stay under their gross.

### Competitor limits

| Product | Limit | Confidence |
|---|---|---|
| StreamYard | No stream-hours limit on paid plans; recording capped 10 h per stream (Core/Advanced/Teams), 24 h (Business). | CONFIRMED (via proxy summary) |
| Riverside | Live stream "up to 8 hours"; studio recording ends automatically after ~15 h, best under 4 h. | CONFIRMED (via proxy) |
| Restream Studio | Recording per stream: Free 6 h, Standard/Professional 10 h. No stream-length cap stated. | CONFIRMED (page) |
| Live Lobby | No show-length limit stated. | NOT CONFIRMED |

Most competitors cap the stream or recording at roughly 6 to 10 hours. A hard, product-owned limit is the norm.

## Part 1 — Rules (normative)

Owner-approved rules (2026-11-16). Each is a requirement with a stable ID and an example, stated as behaviour only. How each rule is enforced once a room exists is Part 3; the planning cap is Part 2.

The current single-show prices are €19, €29, €39, €49, €59 and €69. Every audience bracket includes the same features. The earlier cost scenarios above use the prices at the time they were written.

#### REQ: included-length

Included length is 2 hours of live time at every price level. There is no feature difference between price levels.

Example: a show at the €19 price and a show at any higher price each include 2 hours of elapsed live time.

#### REQ: included-room-person-minutes

For one paid video show, the six audience brackets in ascending order include 600, 1,200, 1,800, 2,400, 3,000 and 3,600 in-room person-minutes. The plan preview shows the allowance for the selected bracket. When reviewing an actual purchase, the creator sees the allowance for the server-verified bracket. Each figure is per show, including shows in a pack or recurring plan.

Example: a pricing link for the largest bracket shows 3,600 person-minutes. If verification places the creator in the smallest bracket for this purchase, the reviewed offer shows 600 person-minutes per show.

Which attendance counts, including host and pre-live time, any person-minute top-up from an extension, recorded-question allowances, and what happens when the room allowance is reached remain open. Elapsed-time warnings and cutoffs in this draft apply to the live clock. [Decision L31](https://github.com/sneat-co/backstage/blob/62fa473f5e4f078260100d2e3137e115e0ad066b/docs/askstage/DECISIONS.md) · [Section 7b and question 14](https://github.com/sneat-co/backstage/blob/62fa473f5e4f078260100d2e3137e115e0ad066b/spec/ideas/askstage-referrals.md)

#### REQ: extension

Live time may be extended in 30-minute blocks, 4 EUR per block, up to 4 hours of live time in all. An extension is granted only while the show is live and before its limit. The charge belongs to the payment extension (Paymentus); this product only requests it and writes no money logic. Who may buy an extension is Decision 4 (default: a Space owner or admin, on the Space's payment method).

Example: ten minutes before the limit a Space owner or admin taps Extend; a confirmed 4 EUR charge moves the limit from 2 h to 2 h 30 m; a declined card changes nothing.

#### REQ: extension-idempotency

A paid extension is never applied twice. The same confirmed charge, applied twice, moves the limit once.

Example: a retried confirmation for charge `ch_123` advances the limit by 30 minutes once, not twice.

#### REQ: extension-refund

A confirmed charge whose extension is not granted is always handed back. This product must request the refund through the payment extension's refund contract, by the charge's identity; the refund itself is the payment extension's, not AskStage's.

Example: Paymentus confirms `ch_124` but the extension cannot be granted; AskStage asks Paymentus to refund `ch_124` and the limit stays put.

#### REQ: warnings-and-wrap-up

Warnings to the host appear at 10 minutes and at 2 minutes before the limit. At the 10-minute warning the extension is offered — only while the limit is below 4 hours and only to whoever Decision 4 allows. At the limit a 2-minute wrap-up runs, then the stream stops and everyone is disconnected. The show ends exactly as a host's End.

Example: at 10 minutes left the host is warned and the authorized buyer is offered the extension; at 2 minutes left the host is warned again; at the limit a 2-minute wrap-up runs, then the stream stops and everyone is disconnected, exactly as a host's End.

#### REQ: room-size

Room size is at most 10 people connected (the host, the caller on air, and backstage).

Example: a room holding host + 1 caller on air + 8 backstage (10 people) accepts no 11th person.

#### REQ: recording-off

Recording is off unless the host asks for it; when on, it is capped at the granted live limit plus the 2-minute wrap-up (Decision 5).

Example: a show records nothing unless the host turns recording on; recording stops at the live limit plus the wrap-up.

#### REQ: idle-rules

The room opens 30 minutes before the planned time, not earlier. It closes if the host is not connected for 10 minutes in a row during a live show (the show ends). It closes if the show has not gone live 60 minutes after the planned time, and a video show cannot go live after that (Decision 2: the organiser moves the date first).

Example: a show planned for 19:00 opens its room at 18:30; a host disconnected for 10 straight minutes mid-show ends the show; a room whose show is not live by 20:00 closes, and that show cannot go live until its date is moved.

#### REQ: per-day-guard

Abuse guard: per account per day at most 3 video shows, where "per account" is per Space (Decision 1). Paid extensions do not count toward the guard (they are paid separately and are profitable). The earlier "8 show-hours" rule is dropped (owner, 2026-11-16).

Example: a Space that already ran 3 video shows today is refused a 4th; a show extended to 4 hours still counts as one show.

#### REQ: enforcement-two-layers

The limits above are enforced in two layers: by AskStage's own clock and by the video provider, so that a failure of AskStage's code cannot leave a room, a stream or a recording running past its limit.

Example: a room whose provider-side limit has passed ends even if AskStage's clock is dead; an 11th person is refused at the provider; streaming and recording stop at the provider even if AskStage cannot reach it.

## Part 2 — Buildable now: planned-length cap (normative)

This part is implementable against the existing planning backend and frontend, with no video room. A free text show keeps today's week limit: there is no new cap for free text shows (a lower cap would break the dating routes). Revisit the text limit only if the week is abused.

#### REQ: planned-length-cap

The planned length of a video show may not exceed 4 hours (240 minutes): the included 2 hours plus the 2 hours of possible extensions. Free text shows are not capped.

Example: the planning routes refuse a video show planned for 5 hours and accept 4 h 00 min; a text show still accepts a week.

#### REQ: planned-length-screen

The length dropdown offers, for every level, 15, 30, 45, 60, 90, 120, 180 and 240 minutes — the list that already exists and already stops at 4 hours, so video needs no new choices. A stored length that is not one of the choices is still shown; for a video plan that length is then refused on save.

Example: the video plan's dropdown stops at 4 h; a text plan carrying a stored 5-hour length still shows it, switching that plan to video is allowed, and the 5-hour length is refused the next time the date is saved (the form names the 4-hour cap).

### The routes and the screen (verified against the code)

- `set_show_date` / `change_show_date` (`backend/facade4askstage/dating.go`): `dateShow` runs `planShow` first (dating.go:114) — `planner` answers 404 `show_not_found` to everyone but the owner/admin before any show read — then the schedule's 1-to-a-week check (dating.go:121). The one change: inside the transaction, after `readShow` (dating.go:150, 184), a video show whose requested length exceeds 240 minutes is refused 400 `bad_request` and nothing is written; a text show keeps the week limit.
- `edit_show` (`backend/facade4askstage/plan.go`): it does **not** check the stored length. Today it runs `planShow` (plan.go:147), `checkPlanText` (plan.go:151), `checkLevel` (plan.go:154), then in the transaction `mustGet` (plan.go:160) and `s.State != planning` (plan.go:163), both 404 `show_not_found`, before the write; it reads the calendar entry only for a rename, guarded by `f.showEntries != nil` (plan.go:183). So a dated text plan over 240 minutes switched to video is **allowed**: the level becomes video and the stored date and length are unchanged. The length is checked only when the date is next set/changed (above) and at the future video publish. No calendar read is added, so the unwired-calendar case stays as it is (plan.go:183: no title update, the edit still succeeds) and a non-owner and a published show keep 404 `show_not_found` — no 404/409 oracle.
- `publish_show` (`backend/facade4askstage/publish.go`): today it refuses every video plan with 409 `video_not_available` before any length check (publish.go:73-75); the future video publish will refuse a video plan over 240 minutes.
- Screen (`planned-show-page.component.ts`, `plan-dates.ts`, `planning-errors.ts`, `edit-show-page.component.ts`): the dropdown offers the same choices for text and video, and a stored length outside them is still shown. Today `dateProblems` caps every draft at a week with "Pick how long the show runs." (plan-dates.ts:147-151), so a video draft over 240 would reach the API uncaught; and `edit_show` answers without `start`/`durationMinutes` (`edit_show_level.json`), so `setLevel` (planned-show-page.component.ts:739) and the edit page's save (edit-show-page.component.ts:301) would drop a dated plan's date on screen. Smallest change: `dateProblems` takes the show's level and, for video, caps at 240 with a message naming the 4-hour cap, so `saveDate` (planned-show-page.component.ts:674) stops before the API; `DATE_TEXT`'s 400 stays "up to a week" (planning-errors.ts:32, 42) for the text week limit and other bad slots; and `setLevel` and the edit page's save keep the `start`/`durationMinutes` they already had (no reset on a level switch or Remove — the stored length stays in the dropdown until the owner shortens it).

### Acceptance criteria

#### AC: planned-length-routes

**Requirements:** show-length-limit#req:planned-length-cap

`set_show_date` and `change_show_date` accept a video show at exactly 240 minutes and refuse 241 minutes with 400 `bad_request`, writing nothing; a text show at 241 minutes and up to a week is accepted. Test: `backend/facade4askstage/dating_test.go`.

#### AC: planned-length-no-leak

**Requirements:** show-length-limit#req:planned-length-cap

A non-owner calling `set_show_date` or `change_show_date` for a video show over 4 hours gets 404 `show_not_found` — the owner-or-admin check runs first (dating.go:114), so the length refusal never reveals the show. `edit_show` answers no length refusal, so a non-owner and a published show keep their 404 `show_not_found` (plan.go:80-92, 163-165). Tests: `backend/facade4askstage/dating_test.go` (`TestDatingSteps_WhoMayAct`) and `backend/facade4askstage/plan_test.go`.

#### AC: planned-length-level-switch

**Requirements:** show-length-limit#req:planned-length-cap

`edit_show` switching a dated text plan to video succeeds and keeps the stored date and length (at exactly 240 and at over 240); the over-long length is refused only at the next `set_show_date`/`change_show_date` and at the future video publish. Tests: `backend/facade4askstage/plan_test.go` (the switch keeps the date) and `backend/facade4askstage/dating_test.go` (the next date change refuses).

#### AC: planned-length-screen

**Requirements:** show-length-limit#req:planned-length-screen

The dropdown offers 15 to 240 minutes for both levels and a stored length outside that list is still shown; for a video plan, `dateProblems` names the 4-hour cap and `saveDate` does not call the API; `setLevel` and the edit page's save keep the `start`/`durationMinutes` that `edit_show` left out. Tests: `planning-dates.spec.ts` (dateProblems with the level), `planned-show-page.component.spec.ts` (level switch keeps the date; save blocked with the cap message), `edit-show-page.component.spec.ts` (save keeps the date).

## Part 3 — For the video room slices (not normative yet)

This part is not normative now: there is no video room to enforce it against. It tells the future room slices what they must satisfy, what they must solve, and what exists to reuse. The room slice's own sheet will make these exact.

### (a) Constraints the room slices must satisfy

Each is one sentence, derived from the rules in Part 1.

- **C1.** The length clock runs from go-live, not from when the room opens.
- **C2.** Before go-live a room may be occupied for at most 90 minutes: it opens at planned − 30 minutes, closes at planned + 60 minutes if the show is not live, and the show cannot go live after that (Decision 2).
- **C3.** After an accepted extension, neither the room nor the stream may end before the new limit plus the wrap-up.
- **C4.** A show's stream must not outlive its room, the room must not outlive the latest time the rules allow, and a stream or recording must not run on after everyone has left.
- **C5.** Streaming and any recording start only at go-live and run at most the granted live limit plus the 2-minute wrap-up; recording stays off unless the host asked.
- **C6.** At every early close — a host's End, the end of the wrap-up, 10 minutes of host absence, not live at planned + 60, or a cancellation — the room, stream and recording stop together, and a cancelled show never opens its room.
- **C7.** At most 10 people may be connected, enforced at the provider too; a person joins or rejoins only with a fresh short-lived token and only while they still hold active admission.
- **C8.** The host-absence timer runs on a presence signal; the not-live timer runs on the clock and the show's go-live state (planned + 60), and once the wrap-up starts host absence does not cut it short.
- **C9.** The daily guard counts each video show once and never an extension; its subject is the Space (Decision 1), and the room slice resolves its day boundary.
- **C10.** The host board shows the warnings, the wrap-up countdown and the extension offer (only below 4 hours and only to the authorized buyer); the audience page shows no countdown, is never told the limit or that an extension happened, and ends through the existing "ending" then "ended" states.
- **C11.** The limit, the wrap-up and that an extension happened appear only on the staff host board and the extension route, never on a public (`board/{code}/*`) or audience by-code (`my_questions`, `submit_question`, `vote`, `withdraw_question`) answer; no public, audience or staff answer carries a Space or show identifier; and the extension route must not create a way to tell whether a private show exists.
- **C12.** Going live sets the room's end time to go-live plus the granted limit plus the wrap-up and reads it back, failing closed on a mismatch; each accepted extension sets the new end time as an absolute value, idempotently.
- **C13.** Unused included or extended time is never refunded pro-rata; the existing non-delivery refund for a show live under 10 minutes still applies.

### Acceptance criteria (one per constraint)

Each is phrased so a fake clock and a fake provider can prove it later, and marked *to be made exact by the room slice's own sheet*.

- **AC-C1.** With a fake clock, a show whose room opened 30 minutes early and went live at the planned time reaches its limit 120 minutes after go-live. *(to be made exact by the room slice's own sheet)*
- **AC-C2.** With a fake clock, no one can join before planned − 30 minutes, and a room whose show is not live at planned + 60 minutes is closed. *(to be made exact by the room slice's own sheet)*
- **AC-C3.** With a fake clock and a fake provider, after an accepted extension the room and the stream both stay up until the new limit plus the wrap-up. *(to be made exact by the room slice's own sheet)*
- **AC-C4.** With a fake provider, a show's stream is stopped no later than its room, the room ends no later than the latest time the rules allow, and neither a stream nor a recording runs after everyone has left. *(to be made exact by the room slice's own sheet)*
- **AC-C5.** With a fake clock and a fake provider, recording is off unless the host asked, starts no earlier than go-live, and stops at the granted live limit plus the wrap-up. *(to be made exact by the room slice's own sheet)*
- **AC-C6.** With a fake clock, each early close — host End, wrap-up end, 10 minutes of host absence, not live at planned + 60, cancellation — stops the room, stream and recording together, and a cancelled show never opens its room. *(to be made exact by the room slice's own sheet)*
- **AC-C7.** With a fake provider, an 11th person is refused, and a person without active admission is refused a fresh token. *(to be made exact by the room slice's own sheet)*
- **AC-C8.** With a fake presence signal, 10 consecutive minutes of host absence ends the show, and host absence during the wrap-up does not shorten it. *(to be made exact by the room slice's own sheet)*
- **AC-C9.** With a fake clock, the 4th video show of a day is refused, a show extended to 4 hours counts once, and an extension is never counted. *(to be made exact by the room slice's own sheet)*
- **AC-C10.** With a fake clock, the host board shows the warnings, wrap-up countdown and extension offer as specified while the audience page shows none of them, and the show ends through "ending" then "ended". *(to be made exact by the room slice's own sheet)*
- **AC-C11.** The public board and audience by-code answers carry no limit, wrap-up or extension field; the host board and the extension route carry them only to staff; no public, audience or staff answer carries a Space or show identifier; and the extension route answers identically whether or not a private show exists. *(to be made exact by the room slice's own sheet)*
- **AC-C12.** With a fake provider, going live sets and reads back the end time, failing closed on mismatch, and two accepted extensions with the same value change the end time once. *(to be made exact by the room slice's own sheet)*
- **AC-C13.** Ending early produces no pro-rata refund, and a show live under 10 minutes still follows the existing non-delivery refund. *(to be made exact by the room slice's own sheet)*

### (b) Known problems the design must solve

Every finding from both reviews that concerns this part, with the reviewer's evidence.

1. **An extended stream (and recording) ends at the included limit.** At go-live the granted limit is always 120 minutes, and the design starts the stream at go-live bounded by those 122 minutes; on each accepted extension it moves only the room's end, never the running stream, and it is not confirmed that the provider can lengthen a running stream without dropping it. (Review 2, Blocker 1.)
2. **The recording cap rests on an unconfirmed provider parameter, and recording-on contradicted go-live.** No provider recording maximum was confirmed, yet the design required an explicit one at go-live, and the acceptance criterion enabled recording at room creation (planned − 30) instead of at go-live. (Review 2, Blocker 1.)
3. **The extension's role and refusals collide with the by-code route invariants.** The host board answers role "host" to both owners/admins and non-admin hosts, so it needs an explicit capability to hide the offer; the requested 404/403 split contradicts the existing staff-route refusals (unsigned → 401, non-member/contributor → 403, 404 only for unknown or planning codes), and a 403 on a {spaceID, showID} route would create a 404/403 oracle on private planning IDs. (Review 2, Blocker 2.)
4. **The guard counts at go-live but would be enforced at room creation.** Ten shows scheduled for the same time all pass a room-creation check and open ten parallel rooms, while refusing a 4th show later strands a charge already taken at Publish. (Review 2, Major 3.)
5. **A time-zone edit can reset the guard's day window more than once.** Forward and backward zone switches can yield up to 9 live shows in about 12 hours without moving a stored boundary. (Review 2, Major 3.)
6. **There is no Space time-zone field or port for a per-Space day boundary.** `SpaceDbo` has no time zone and its creation counter uses UTC, and adding a field needs a storage schema change. (Review 2, Major 3.)
7. **The old cancelled-show criterion still asserted "show-hours".** After the owner dropped the 8 show-hours rule, the acceptance criterion for a cancelled show still required the show-hours figure to stay unchanged; the room slice must not bring that figure back. (Review 2, Major 3.)
8. **A late show deadlocks after two date moves.** Refusing to start after planned + 60 and telling the host to move the date deadlocks once the show has used its two post-publish moves, and a non-admin host cannot call the date-change route at all. (Review 2, Major 4.)
9. **Rescheduling an open pre-live room breaks the 90-minute bound, with no failure rule.** An in-place change of the room's open/close times does not eject people already connected, three schedules permit 270 pre-live minutes (up to 512 minutes on a 4-hour show), and there is no fail-closed rule when the provider update fails. (Review 2, Major 4.)
10. **Cancellation is missing from the early-close list.** A show cancelled after its room was created would still open at planned − 30 and run to planned + 60. (Review 2, Major 4.)
11. **Re-joining a room ignores active admission.** Fresh tokens are granted to anyone while the room is open, so a finished or removed caller (or any signed-in viewer) can re-enter and fill the ten seats. (Review 2, Major 6.)
12. **An abandoned checkout can block every further extension.** One unsettled charge blocks all further extensions, and an EU 3-D Secure challenge can stay unsettled for 15–30 minutes, outlasting the extension window and ending the show. (Review 2, Major 6.)
13. **The warning and the no-token-timer statements were misplaced.** The 10-minute warning was not qualified to "below 4 hours" and to the authorized buyer, and the "no token timer" assertion was filed under room creation instead of token mint. (Review 2, Minor.)

### (c) Facts about the existing video client (existing code to reuse)

Facts read on 2026-11-16 (origin/main of each repository; not re-verified by running anything).

- **One server-side video client exists**, for CommittedMe mentorship (`commitius`, `backend/daily4commitius`). It creates private rooms with an expiry, forced ejection at expiry, a participant cap, unique user IDs and recording explicitly off, and reads the room back to check each property. It has a call that moves a room's expiry (an absolute update followed by a read-back) — what an extension needs — and a call that removes a person. It never deletes rooms: the provider ends them at expiry. It has no idle or empty-room handling.
- **The shared meeting client library** (`@sneat/ext-meeting`) only joins a room with a URL and a token from the server; it creates nothing.
- **AskStage has no video room code.** The room slices should reuse or lift the existing client rather than write a second one; where the client lives after that is a decision for those slices, not for this feature.
- **Presence metering** exists there in three forms (signed webhooks, presence polling, historical reconciliation). The idle rule "host not connected for 10 minutes" needs a presence signal; which one is an open question below.
- **No charge is tied to a show length today.** The payment specification's only time rule is the approved "delivered after 10 minutes live" threshold for refunds, which AskStage evaluates. An extension is a new, separate charge through Paymentus.

## Decisions for the owner

Each item is a real product choice the approved rules leave open. The resolution written in Parts 1 and 3 follows the default below.

### Decision 1: what "per account" means for the daily guard

**Context:** The guard is "at most 3 video shows per account per day". AskStage scopes shows and its daily counters to a Space, several admins can act in one Space, and one user can own several Spaces, so "per account" needs a subject.

**Options:**
- (a) Per Space. Matches how shows and counters are stored today; a user with several Spaces gets 3 shows in each.
- (b) Per paying user, across all their Spaces. Closer to "one person cannot run up cost", but needs a new per-user counter and is unclear when another admin pays.
- (c) Both. The tightest, and the most to build and explain.

**Trade-offs:** (a) needs no new record and matches today's storage; (b) and (c) add a stored record and more rules.

**Default if not decided:** (a) per Space.

### Decision 2: a video show not live 60 minutes after the planned time

**Context:** The room closes at planned + 60 minutes, but the existing no-start rule keeps the show "scheduled" for 24 hours. Either the show cannot go live after planned + 60 minutes, or it opens a fresh room.

**Options:**
- (a) A video show cannot go live after planned + 60 minutes; the organiser moves the date first.
- (b) Going live later opens a fresh room bounded by the new go-live.
- (c) Leave it undefined and rely on the room's pre-live close.

**Trade-offs:** (a) is simple but adds a rule the host must learn; (b) is more forgiving but reopens the pre-live cost; (c) risks a live show cut off by the pre-live close. The date-move path and its limits are open problem 8.

**Default if not decided:** (a).

### Decision 3: the bounded worst-case loss at the lowest price

**Context:** The margin table above shows a legitimate 9 EUR show with 10 people (the full 90-minute pre-live, streaming on) can cost more than it earned: without recording only unextended, with recording unextended and once-extended, and twice-extended about its net. The typical show (5 people, on time, no recording) is profitable.

**Options:**
- (a) Accept a bounded loss on the worst legitimate 9 EUR show and document it.
- (b) Give the lowest price a smaller room.
- (c) Shorten the pre-live window below 30 minutes.
- (d) Count backstage people against a lower cap at the lowest price.

**Trade-offs:** (a) changes no approved number and is cheapest; (b), (c) and (d) lower the worst cost but change an approved number or add per-price complexity.

**Default if not decided:** (a) accept a bounded loss.

### Decision 4: who may buy an extension, and whose payment method pays

**Context:** The host board serves both the host and moderators, a host need not be a Space owner or admin, and billing routes today admit only owners and admins. The rules do not say who may charge the 4 EUR or whose method is charged.

**Options:**
- (a) Only a Space owner or admin (or a host who is one) may buy, charging the Space's payment method.
- (b) The host may buy via their own Paymentus checkout, whoever they are.
- (c) Moderators may also buy, on the Space's method.

**Trade-offs:** (a) matches today's billing routes and is least surprising; (b) is more flexible but adds a per-person checkout; (c) widens who can spend the Space's money.

**Default if not decided:** (a). The rest of this document assumes (a): the extension offer is shown only to a Space owner or admin.

### Decision 5: the recording time cap

**Context:** Recording is off unless asked, but when asked it must be bounded like streaming, or a forgotten recording runs for the whole room time. The stream's maximum does not stop cloud recording.

**Options:**
- (a) Cap recording at the granted limit plus 2 minutes — the same maximum as streaming.
- (b) Cap recording at the whole room time (pre-live plus limit plus wrap-up).
- (c) No product cap; rely on the provider's own recording limit (the report found none confirmed).

**Trade-offs:** (a) is cheapest and simplest; (b) captures the pre-live portion but raises the worst-case recording cost; (c) unbounds the recording.

**Default if not decided:** (a).

## Out of Scope

- Changing any live price. The existing show prices are unchanged; the 4 EUR extension block is a new charge handled by Paymentus.
- The host-hosted (self-hosted) mode, tracked as the idea `askstage-self-hosted-shows` in the strategy repository.
- Recording retention.

## Open Questions

- Which presence signal drives the idle rule (webhooks, polling, or both), and how late it may be.
- Confirm with the provider whether there is any account-level spending cap or usage alert, and whether streaming keeps billing with nobody connected. The report could not confirm either.
- VAT treatment of the extension charge: it follows the existing decision for charges — do not re-open that decision.
- Whether the ≈ 8.50 EUR net after payment fees and the fee on each 4 EUR extension are right (confirm the payment-fee figure).

The owner decisions above (Decisions 1 through 5) are open until the owner answers them.

---

*This document follows the https://specscore.md/feature-specification*
