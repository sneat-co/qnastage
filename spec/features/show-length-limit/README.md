---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Show length limit for paid video shows

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

Paid video shows get a hard length limit: 2 hours included at every price level, optional paid extensions up to 4 hours total, host warnings and a 2-minute wrap-up, and matching limits enforced at the video provider so a forgotten room cannot run away. The planning screen is capped to match.

## Problem

Paid video shows run in a room at a video provider (Daily.co). The provider bills per participant-minute, plus per-minute streaming and per-minute recording. The provider has no hard spending cap that we found (none found; to be confirmed with the provider). A show sold for 9 EUR and left running costs more than it earned.

Today the product has no video room code and no limit of any kind. The planning screen accepts a planned length of up to a week. A free text show has only the 6-hour automatic end.

Figures below come from the research report `spec/research/askstage-host-hosted-video-2026-11.md` (in the strategy repository). Confidence marks follow the report: CONFIRMED = read in a source the report fetched; NOT CONFIRMED = could not verify; MY INFERENCE = reasoning, not read.

### Cost per hour

Daily list rates, read from the pricing page on 2026-11-16 (CONFIRMED): $0.004 per participant-minute, $0.015 per streaming (RTMP) encoded minute, $0.01349 per recorded minute plus $0.003 per minute of storage. Assumptions: 60 minutes of show, everyone connected all 60 minutes, the free 10,000 monthly minutes ignored (worth at most $40 once).

| Room | Calls only | With streaming | With streaming and recording |
|---|---|---|---|
| 5 people (host, 1 on air, 3 backstage) | $1.20 | $2.10 | $2.91 ($3.09 with storage) |
| 10 people (host, 1, 8 backstage) | $2.40 | $3.30 | $4.11 ($4.29) |
| 20 people | $4.80 | $5.70 | $6.51 ($6.69) |

Reasoning per cell (5 people): participants = 5 × 60 × $0.004 = $1.20. Streaming = 60 × $0.015 = $0.90, so calls + streaming = $2.10. Recording = 60 × $0.01349 ≈ $0.81, so calls + streaming + recording = $2.91; storage adds 60 × $0.003 = $0.18, giving $3.09. The 10- and 20-person rows scale the participant term (10 × 60 = 600 → $2.40; 20 × 60 = 1,200 → $4.80) and keep the same $0.90 streaming and $0.81 recording terms.

### Forgotten rooms

2 participants, streaming on, no recording (MY INFERENCE arithmetic on the CONFIRMED rates above):

| Case | Cost |
|---|---|
| 24 h, 2 connected, streaming on, no cap | Participants 2 × 1,440 × $0.004 = $11.52; streaming 1,440 × $0.015 = $21.60. Total **$33.12**. |
| 30 days, same | Participants 2 × 1,440 × 30 × $0.004 = $345.60; streaming 1,440 × 30 × $0.015 = $648.00. Total **$993.60**. |
| Same, stream stopped by `maxDuration` at 3 h | Streaming 180 × $0.015 = $2.70; participants unchanged. **$14.22 per day**; **$348.30 per 30 days** if only one stream session runs. |
| Nobody connected | Participants 0. **$0**. |

Notes from the report: an empty room bills $0 (CONFIRMED, a 2019 provider blog post). Whether streaming keeps billing with nobody connected is NOT CONFIRMED — this is an open question for the provider.

### Margin at the lowest price

- Net per 9 EUR show after payment fees ≈ 8.50 EUR. This is an assumption; the payment-fee figure is not yet confirmed.
- A 5-person streamed show ≈ 1.95 EUR per hour (the $2.10/hour cell above, converted at ≈ 1.07 USD per EUR, the report's assumption).
- 90 minutes ≈ 1.95 × 1.5 ≈ 2.90 EUR. 2 hours ≈ 1.95 × 2 ≈ 3.90 EUR. 4 hours ≈ 1.95 × 4 ≈ 7.80 EUR, which is about break-even against the ≈ 8.50 EUR net (about 0.70 EUR left).

### Competitor limits

| Product | Limit | Confidence |
|---|---|---|
| StreamYard | No stream-hours limit on paid plans; recording capped 10 h per stream (Core/Advanced/Teams), 24 h (Business). | CONFIRMED (via proxy summary) |
| Riverside | Live stream "up to 8 hours"; studio recording ends automatically after ~15 h, best under 4 h (one search snippet said 6 h — conflict not resolved). Platform caps also apply. | CONFIRMED (via proxy) |
| Restream Studio | Recording per stream: Free 6 h, Standard/Professional 10 h. No stream-length cap stated. | CONFIRMED (page) |
| Live Lobby | No show-length limit stated. | NOT CONFIRMED (absence of a cap is not a promise) |

Most competitors cap the stream or recording at roughly 6 to 10 hours. A hard, product-owned limit is the norm.

## Behavior

This feature specifies behaviour only. It changes no live price. Every number below is written with its reasoning.

### Owner-approved rules (approved by the owner on 2026-11-16)

#### REQ: included-length

Included length is 2 hours at every price level. There is no feature difference between price levels.

Example: a show at the 9 EUR price and a show at any higher price each include exactly 2 hours of live time.

#### REQ: extension

The host can extend in 30-minute blocks, 4 EUR per block, up to 4 hours of live time total. The charge belongs to Paymentus (consume its contract; no money logic lives here). An extension is only possible while the show is live and before the limit. A failed or unconfirmed payment extends nothing.

Example: ten minutes before the limit the host taps Extend, Paymentus confirms a 4 EUR charge, and the limit moves from 2 h to 2 h 30 m; a declined card changes nothing.

#### REQ: warnings-and-wrap-up

Warnings to the host appear at 10 minutes and at 2 minutes before the limit, on the host board; the 10-minute one offers the extension. At the limit a 2-minute wrap-up runs (the audience is not shown a countdown), then the stream to the outside platform stops and everyone is disconnected. The show ends exactly as a host's End.

Example: at 10 minutes left the host board warns and offers Extend; at 2 minutes left it warns again; at the limit a 2-minute wrap-up runs with no audience countdown, then the stream stops and everyone is disconnected, exactly as a host's End.

#### REQ: room-size

Room size is at most 10 people connected (the host, the caller on air, and backstage).

Example: a room holding host + 1 caller on air + 8 backstage (10 people) accepts no 11th person.

#### REQ: recording-off

Recording is off unless the host asks for it.

Example: a show records nothing unless the host turns recording on.

#### REQ: idle-rules

The room opens 30 minutes before the planned time, not earlier. It closes if the host is not connected for 10 minutes in a row during a live show (the show ends). It closes if the show has not gone live 60 minutes after the planned time (the room closes; the show itself follows the existing no-start rule).

Example: a show planned for 19:00 opens its room at 18:30; a host disconnected for 10 straight minutes mid-show ends the show; a room whose show is not live by 20:00 closes.

#### REQ: per-day-guard

Abuse guard: per account per day at most 3 video shows and 8 show-hours.

Example: an account that already ran 3 video shows today is refused a 4th; an account that already used 8 show-hours today is refused another.

#### REQ: enforcement-two-layers

Enforcement is in two layers: our own clock AND limits set at the provider when the room is created. The provider-side limits are:

- Room `nbf` = planned start − 30 minutes (no one joins before; the 30 minutes comes from the idle rule).
- Room `exp` = planned start + 3 h 02 min, with `eject_at_room_exp: true` (forced ejection at expiry). The 3 h 02 min is the latest go-live (planned + 60 min) plus the included 2 h plus the 2-minute wrap-up, so the room cannot outlive a legitimate included-length show. At go-live our clock tightens this to go-live + 2 h 02 min.
- Room `max_participants` = 10 (the room-size rule).
- No token-level time limit (`eject_after_elapsed`, `eject_at_token_exp`) is set. The existing video client used for CommittedMe mentorship omits both on purpose, because either one overrides the room's own timers; the room expiry with forced ejection is the per-person bound. A person's token is short-lived (valid for joining for at most 2 minutes), as in that client.
- An explicit `maxDuration` = 4 h 02 min (242 minutes) when streaming starts. This is the maximum 4 h live plus the 2-minute wrap-up. It must always be set because the provider's two documentation pages disagree on the default (3 h vs 24 h, per the report).

A bug on our side must not be able to leave a room running. If every layer of ours fails and only the provider's limits act, one forgotten show is bounded to a single session: room occupancy ≤ 5 h 32 min (332 min: the room opens 30 minutes before the planned time and its expiry can be moved at most to the planned time + 5 h 02 min) at ≤ 10 participants, and streaming ≤ 4 h 02 min (242 min). At list rates that is about $13.28 of participant minutes (10 × 332 × $0.004) plus $3.63 of streaming (242 × $0.015), i.e. about $16.91; if the host had asked for recording, add 242 × $0.01349 = $3.26 plus $0.73 storage, i.e. about $20.90. That is roughly 16 EUR (or 20 EUR with recording) at ≈ 1.07 USD per EUR, and it cannot repeat without another show. The unbounded forgotten room, by contrast, costs $33.12 per day and $993.60 per month.

Example: a room is created with `nbf`, `exp` + forced ejection, no token-level timer, an explicit stream `maxDuration`, and the participant cap, so even with our clock dead the room ends at its expiry.

#### REQ: planned-length-cap

The planned length of a video show on the planning screen may not exceed the included 2 hours plus possible extensions, i.e. 4 hours. A text show's planned length may not exceed 6 hours (its automatic end). Today the screen accepts up to a week.

Example: the planning screen refuses a video show planned for 5 hours (accepts at most 4 h 00 min) and a text show planned for 7 hours (accepts at most 6 h 00 min).

### Behaviour the spec settles

Each rule below is the coordinator's proposal, not owner-approved.

#### REQ: clock-starts-at-go-live

Coordinator's proposal, not owner-approved.

The length clock starts at go-live, not at room open.

Example: a host who opens the room 30 minutes early and goes live at the planned time has the full 2 hours from go-live.

#### REQ: pre-go-live-bounded

Coordinator's proposal, not owner-approved.

Time before go-live is bounded by the idle rules: the provider refuses joins before planned − 30 minutes (room `nbf`), and our clock closes the room at planned + 60 minutes if the show has not gone live. A host is therefore in the room for at most 90 minutes before going live (30 early + 60 grace).

Example: a room opens 30 minutes before the planned time and closes at planned + 60 minutes if the show has not gone live.

#### REQ: extension-moves-provider-expiry

Coordinator's proposal, not owner-approved.

Each accepted extension moves the provider-side room expiry forward 30 minutes at the provider, up to go-live + 4 h 02 min. The extension is granted only after that provider call succeeds. If the call fails, the extension is not granted and the limit stays where it was, so the provider never cuts the show early because of our failure.

Example: extending from 2 h to 2 h 30 m first moves the room expiry forward 30 minutes at the provider; if that call fails the extension is not granted and the limit stays at 2 h.

#### REQ: unused-time-not-refunded

Coordinator's proposal, not owner-approved.

Unused included or extended time is not refunded.

Example: a host who ends 10 minutes into a 2-hour show gets no refund of the unused 1 h 50 m.

#### REQ: moment-display

Coordinator's proposal, not owner-approved.

What the audience page and the host board show at each moment:

| Moment | Host board | Audience page |
|---|---|---|
| Room open, not yet live | "Not live" state with a Go-live control; the length clock is not running. | Waiting screen ("the show starts soon"). |
| Go live | Length clock starts at 0:00 and counts toward the 2 h included limit. | Live stream begins. |
| 10 minutes before the limit | Warning "10 minutes left" plus the Extend offer (30 min for 4 EUR). | No change; no countdown is shown. |
| 2 minutes before the limit | Warning "2 minutes left"; the Extend offer is now closed (too late to confirm a payment). | No change. |
| At the limit | 2-minute wrap-up starts; the host sees the wrap-up countdown. | No countdown; the audience keeps watching during the wrap-up. |
| End of wrap-up | The show ends exactly as a host's End. | Stream to the outside platform stops; the audience page shows the ended state. |
| Extension accepted | The clock's limit moves forward 30 minutes; warnings re-arm for the new limit. | No change; the audience is not told. |

Example: at 10 minutes left the host board warns and offers Extend while the audience page shows the show unchanged.

#### REQ: cancelled-show-not-counted

Coordinator's proposal, not owner-approved.

A show cancelled before going live is not counted by the per-day guard.

Example: a show cancelled before go-live does not count toward the day's 3 shows or 8 show-hours.

#### REQ: per-day-time-zone

Coordinator's proposal, not owner-approved.

"Per day" is UTC unless the account has a time zone, in which case the account's zone is used.

Example: an account in Berlin has its daily guard reset at Berlin midnight; an account with no zone resets at UTC midnight.

#### REQ: caller-at-limit

Coordinator's proposal, not owner-approved.

A caller on air at the limit stays on through the 2-minute wrap-up and is disconnected with everyone else at its end.

Example: a caller on air at the limit is not cut early; they get the same 2-minute wrap-up and are disconnected at its end.

## Acceptance Criteria

### AC: included-length-2h

**Requirements:** show-length-limit#req:included-length

With a fake clock, a live video show at any price level reaches its limit exactly 120 minutes after go-live.

### AC: extension-blocks-4eur

**Requirements:** show-length-limit#req:extension

Each confirmed 30-minute extension advances the limit by 30 minutes, to at most 240 minutes after go-live. A 5th block, an extension before go-live, or an unconfirmed payment leaves the limit unchanged.

### AC: warnings-wrap-up

**Requirements:** show-length-limit#req:warnings-and-wrap-up

With a fake clock, the host board shows the extension-offering warning at limit − 10 minutes and a warning at limit − 2 minutes. At the limit a 2-minute wrap-up runs with no audience countdown, then streaming stops and all participants are disconnected exactly as on a host's End.

### AC: room-cap-10

**Requirements:** show-length-limit#req:room-size

A room is created with `max_participants` = 10, and the fake provider refuses an 11th connection.

### AC: recording-off-default

**Requirements:** show-length-limit#req:recording-off

A room created without the host asking for recording has recording off at the provider.

### AC: idle-timeouts

**Requirements:** show-length-limit#req:idle-rules

A room's `nbf` = planned start − 30 minutes. With a fake clock, the room closes if the host is not connected for 10 consecutive minutes during a live show, and the room closes at planned + 60 minutes if the show has not gone live.

### AC: per-day-guard

**Requirements:** show-length-limit#req:per-day-guard

The 4th video show of a day, and a show that would exceed 8 show-hours for the day, are refused with a limit-exceeded error.

### AC: provider-backstop

**Requirements:** show-length-limit#req:enforcement-two-layers

A room created for a show has `nbf` = planned − 30 min, `exp` = planned + 3 h 02 min with `eject_at_room_exp`, no token-level `eject_after_elapsed` or `eject_at_token_exp`, stream `maxDuration` = 4 h 02 min, and `max_participants` = 10. With our clock disabled, the room is still forcibly ended by the provider at expiry.

### AC: planned-length-caps

**Requirements:** show-length-limit#req:planned-length-cap

The planning route rejects a video show planned longer than 4 h and a text show planned longer than 6 h, and accepts 4 h 00 min and 6 h 00 min.

### AC: clock-go-live

**Requirements:** show-length-limit#req:clock-starts-at-go-live

A show whose room opened 30 minutes early and went live at the planned time reaches its limit 120 minutes after go-live, not 90 minutes after go-live.

### AC: pre-live-bounded

**Requirements:** show-length-limit#req:pre-go-live-bounded

A participant cannot join before planned − 30 minutes, and a room whose show is not live at planned + 60 minutes is closed.

### AC: extension-expiry-fallback

**Requirements:** show-length-limit#req:extension-moves-provider-expiry

Each confirmed extension first moves the room expiry forward 30 minutes at the fake provider; if that call fails, the extension is not granted and the limit does not advance.

### AC: no-refund

**Requirements:** show-length-limit#req:unused-time-not-refunded

Ending a show before its limit produces no refund transaction (Paymentus is not asked to refund).

### AC: moment-display-table

**Requirements:** show-length-limit#req:moment-display

At each moment in the moment/host-board/audience-page table, the host board and audience page show exactly the table's content.

### AC: cancelled-not-counted

**Requirements:** show-length-limit#req:cancelled-show-not-counted

A show cancelled before go-live leaves the account's daily video-show count and show-hours unchanged.

### AC: per-day-zone

**Requirements:** show-length-limit#req:per-day-time-zone

The per-day guard's day boundary is the account's time zone when one is set, and UTC otherwise.

### AC: caller-at-limit

**Requirements:** show-length-limit#req:caller-at-limit

A caller on air at the limit remains connected through the 2-minute wrap-up and is disconnected at its end with everyone else.

## Existing code to reuse

Facts read on 2026-11-16 (origin/main of each repository; not re-verified by running anything).

- **One server-side video client exists**, for CommittedMe mentorship (`commitius`, `backend/daily4commitius`). It already creates private rooms with an expiry, forced ejection at expiry, a participant cap, unique user IDs and recording explicitly off, and it reads the room back to check each property. It has a call that moves a room's expiry (an absolute update followed by a read-back), which is what an extension needs, and a call that removes a person. It never deletes rooms: the provider ends them at expiry. It has no idle or empty-room handling.
- **The shared meeting client library** (`@sneat/ext-meeting`) only joins a room with a URL and a token from the server; it creates nothing.
- **AskStage has no video room code.** The room slices should reuse or lift the existing client rather than write a second one (the Videoroomius program); where the client lives after that is a decision for those slices, not for this feature.
- **Presence metering** exists there in three forms (signed webhooks, presence polling, historical reconciliation). The idle rule "host not connected for 10 minutes" needs a presence signal; which one is an open question below.
- **No charge is tied to a show length today.** The payment specification's only time rule is the approved "delivered after 10 minutes live" threshold for refunds, which AskStage evaluates. An extension is a new, separate charge.
- **Prices** (the live pricing page and its source file agree): 9, 19, 29, 39, 49 and 59 EUR per show by audience size, "same features at every size". The page states no length limit; adding "2 hours included" to it is a change to a public page and needs the owner's word.

## Build Split

Buildable now, without a video room:

- The planned-length caps (`REQ: planned-length-cap`) on the planning routes and screens: video ≤ 4 h, text ≤ 6 h.
- The limit rules as a small pure package with tests (a fake clock, no provider): included length, extension count and cost, warning times, wrap-up start, room-expiry arithmetic, and the per-day guard counting. The room slices will call this package.

Waits for the video-room slices (everything touching the provider):

- Creating rooms with `nbf`, `exp`, `eject_at_room_exp`, `max_participants`; short-lived join tokens with no token-level timer; the explicit stream `maxDuration`; moving room expiry on extension; the watchdog; the host-board warnings and wrap-up; disconnect; and per-day guard enforcement where a room is created.

## Out of Scope

- Changing any live price. The existing show prices are unchanged; the 4 EUR extension block is a new charge handled by Paymentus.
- The host-hosted (self-hosted) mode, tracked as the idea `askstage-self-hosted-shows` in the strategy repository.
- Recording retention.

## Open Questions

- Which presence signal drives the idle rule (webhooks, polling, or both), and how late it may be.
- The order of payment and the provider call for an extension: the room expiry must be moved only for a confirmed payment, and a payment must not be kept if the expiry could not be moved. The exact sequence and the refund path belong to the payment contract and are to be settled with it.

- Confirm with the provider whether there is any account-level spending cap or usage alert, and whether streaming keeps billing with nobody connected. The report could not confirm either.
- VAT treatment of the extension charge: it follows the existing decision for charges — do not re-open that decision.
- Whether the ≈ 8.50 EUR net after payment fees is right (confirm the payment-fee figure).

---
*This document follows the https://specscore.md/feature-specification*
