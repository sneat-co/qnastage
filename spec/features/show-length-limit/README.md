---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Show length limit for paid video shows

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/show-length-limit?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

Paid video shows get a hard length limit: 2 hours included at every price level, optional paid extensions up to 4 hours total, host warnings and a 2-minute wrap-up, and matching limits enforced at the video provider so a forgotten room cannot run away. The planning screen is capped to match. The loss per show is bounded, not zero: the typical show is profitable, and only a worst-case unextended 9 EUR show can cost more than it earned.

## Problem

Paid video shows run in a room at a video provider (Daily.co). The provider bills per participant-minute, plus per-minute streaming and per-minute recording. The provider has no hard spending cap that we found (none found; to be confirmed with the provider). A show sold for 9 EUR and left running costs more than it earned, so the room, stream and recording each need a hard, product-owned bound.

Today the product has no video room code and no limit of any kind. The planning screen's length dropdown offers 15 to 240 minutes (4 hours) for every level, text included. The date form and the routes accept a planned length of up to a week (10,080 minutes); a show already carrying a longer length is shown even though it is not one of the dropdown's choices.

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

Net per 9 EUR show after payment fees ≈ 8.50 EUR. This is an assumption; the payment-fee figure is not yet confirmed.

Typical case — 5 people, on time, no recording, 2 h live plus the 2-minute wrap-up (122 minutes):

- Participants 5 × 122 × $0.004 = $2.44.
- Streaming 122 × $0.015 = $1.83.
- Total **$4.27 ≈ 3.99 EUR**, leaving ≈ 4.51 EUR of the ≈ 8.50 EUR net.

Worst legitimate unextended 9 EUR show — 10 people, the full 90-minute pre-live, 2 h live plus 2-minute wrap-up (212 minutes of room occupancy), streaming on, no recording:

- Participants 10 × 212 × $0.004 = $8.48.
- Streaming 122 × $0.015 = $1.83.
- Total **$10.31 ≈ 9.64 EUR**, more than the ≈ 8.50 EUR net and more than the 9.00 EUR gross.
- With recording (counted for the whole 212 room minutes): + 212 × $0.01649 = $3.50, giving **$13.81 ≈ 12.90 EUR**.

A 4-hour show sells for 25 EUR gross (9 EUR + four 4 EUR extensions). Even its worst case stays under the gross: 10 people, 90 minutes pre-live, 242 minutes streaming = 10 × 332 × $0.004 + 242 × $0.015 = $13.28 + $3.63 = **$16.91 ≈ 15.80 EUR**. Only the unextended 9 EUR show with 10 people can lose money, and the loss is bounded (see `REQ: provider-early-close` and the backstop arithmetic below).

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

Abuse guard: per account per day at most 3 video shows. Paid extensions do not count toward the guard: they are paid separately and are profitable.

Example: an account that already ran 3 video shows today is refused a 4th; a show extended to 4 hours still counts as one show.

Owner's decisions of 2026-11-16: extensions are outside the guard, and the earlier "8 show-hours" rule is dropped (with extensions excluded, three shows at the included 2 hours are 6 hours, so it could never act). What "per account" means (the paying user or the Space) is still open: see Decision 1; which day owns a show: Decision 6.

#### REQ: enforcement-two-layers

Enforcement is in two layers: our own clock AND limits set at the provider when the room is created. The provider-side limits include the room's not-before and expiry with forced ejection, a participant cap, and an explicit streaming maximum. No token-level time limit (`eject_after_elapsed`, `eject_at_token_exp`) is set: the existing video client used for CommittedMe mentorship omits both on purpose, because either one overrides the room's own timers; the room expiry with forced ejection is the per-person bound. A person's token is short-lived (valid for joining for at most 2 minutes), as in that client.

The derived values for those provider limits depend on `REQ: clock-starts-at-go-live`, a coordinator proposal below, so they are written there, not here.

Example: a room is created with `nbf`, `exp` + forced ejection, no token-level timer, an explicit stream maximum, and the participant cap, so even with our clock dead the room ends at its expiry.

#### REQ: planned-length-cap

The planned length of a video show may not exceed 4 hours: the included 2 hours plus the 2 hours of possible extensions. The planning routes and screen refuse a longer video show. The cap for a free text show is a separate, coordinator proposal (`REQ: text-length-cap`) because it lowers today's limit and needs the owner's word.

Example: the planning screen and routes refuse a video show planned for 5 hours and accept 4 h 00 min.

### Behaviour the spec settles

Each rule in this section is the coordinator's proposal, not owner-approved, unless it only restates an owner-approved number.

#### REQ: clock-starts-at-go-live

Coordinator's proposal, not owner-approved.

The length clock starts at go-live, not at room open.

Example: a host who opens the room 30 minutes early and goes live at the planned time has the full 2 hours from go-live.

#### REQ: pre-go-live-bounded

Coordinator's proposal, not owner-approved.

Time before go-live is bounded by the idle rules: the provider refuses joins before planned − 30 minutes (room `nbf`), and the room closes at planned + 60 minutes if the show has not gone live. A host is therefore in the room for at most 90 minutes before going live (30 early + 60 grace).

Example: a room opens 30 minutes before the planned time and closes at planned + 60 minutes if the show has not gone live.

#### REQ: text-length-cap

Coordinator's proposal, not owner-approved.

A free text show's planned length may not exceed 6 hours. Today the routes accept up to a week (10,080 minutes) for a text show, so this lowers a live limit and is a breaking change for the dating routes: it needs the owner's word (Decision 4). It is written here as the proposal so the routes and screen can be specified, but it is not owner-approved.

Example: the planning routes refuse a text show planned for 7 hours and accept 6 h 00 min.

#### REQ: planned-length-screen

Coordinator's proposal, not owner-approved.

The screen's length dropdown offers, per level: for a video show, 15, 30, 45, 60, 90, 120, 180 and 240 minutes (the existing list, which already stops at 4 hours); for a text show, those choices plus 300 and 360 minutes once the 6-hour cap is approved (today the dropdown stops at 240 minutes for text too). A stored length that is not one of the choices is still shown, and a length over the level's cap is refused on save.

Example: a video plan's dropdown stops at 4 h; a text plan's dropdown adds 5 h and 6 h; a plan already carrying a stored 5-hour length still shows it, but saving it as video is refused.

### Money: the extension charge (Paymentus)

An extension is a charge made through the payment extension (Paymentus). This product must guarantee the following, and it needs the following from Paymentus's contract. It never writes money logic here.

#### REQ: extension-idempotency

Coordinator's proposal, not owner-approved.

Applying an extension is idempotent by the charge's identity. The same confirmed Paymentus charge applied twice moves the limit once.

Example: a retried confirmation webhook for charge `ch_123` advances the limit by 30 minutes once, not twice.

#### REQ: extension-one-unsettled

Coordinator's proposal, not owner-approved.

At most one unsettled extension is allowed per show at a time. The screen offers no second Extend, and the server accepts none, until the previous charge has settled.

Example: while charge `ch_123` is still settling, a second Extend tap is refused; after it settles, the next block can be bought.

#### REQ: extension-cutoff

Coordinator's proposal, not owner-approved.

One server-side cutoff governs both the rule and the screen: limit − 2 minutes, the moment the 2-minute warning fires. The screen closes the Extend offer then, and the server refuses an extension whose charge is not settled by then. This is consistent with the owner-approved "before the limit".

Example: at 2 minutes before the limit the offer is closed and the server refuses a new extension; a charge that settles only at limit − 1 minute is handed back.

#### REQ: extension-refund

Coordinator's proposal, not owner-approved.

A confirmed charge whose extension cannot be granted — the provider call failed, the show has ended or is past its cutoff, or the block limit is reached — is always handed back. This product must request the refund through Paymentus's refund contract, by the charge's identity; the refund execution is Paymentus's, not AskStage's. This depends on that contract offering a full refund or reversal.

Example: Paymentus confirms `ch_124` at 3 h 30 m but the provider call fails; AskStage asks Paymentus to refund `ch_124` and the limit stays at 3 h 30 m.

### Provider-side limits

Every derived value below is absolute and consistent. The room's expiry is always `go-live + granted limit + 2 minutes`.

#### REQ: provider-expiry

Coordinator's proposal, not owner-approved.

At go-live the room's expiry is set to `go-live + granted limit + 2 minutes` and read back; if the read-back does not match, the show does not go live (fail closed). Each accepted extension sets the same formula for the new granted limit as an absolute value; setting the same value twice changes nothing (idempotent).

Example: going live at 19:00 sets expiry to 21:02 and reads it back; extending to 2 h 30 m sets expiry to 21:32; a retried extension sets 21:32 again, not 22:02.

#### REQ: provider-prelive

Coordinator's proposal, not owner-approved.

Before go-live the room's `nbf` and expiry bound the pre-live period: `nbf` = planned − 30 minutes, expiry = planned + 60 minutes. The provider closes the room at that expiry if the show has not gone live, matching our clock's "not live 60 minutes after planned" rule.

Example: a room for a 19:00 show has `nbf` = 18:30 and expiry = 20:00 until the show goes live.

#### REQ: provider-stream-max

Coordinator's proposal, not owner-approved.

Streaming starts only at go-live, with an explicit maximum of the remaining granted time plus the 2-minute wrap-up. Recording, when the host asked for it, starts only at go-live too, with its own explicit maximum equal to the same remaining granted time plus the 2-minute wrap-up. A stream restart passes the remaining time, not the full maximum.

Example: a show 30 minutes into a 2-hour limit starts a stream with a 92-minute maximum (90 left + 2); a restart after a drop passes the 92-minute remaining, not 122.

#### REQ: provider-date-change

Coordinator's proposal, not owner-approved.

Changing a show's date moves or replaces the room's `nbf` and expiry to the new planned time. A video show cannot go live after planned + 60 minutes: to start later, the organiser moves the date first (Decision 2).

Example: moving a 19:00 show to 21:00 also moves the room's `nbf` to 20:30 and its expiry to 22:00; a host pressing Start at 20:15 (planned + 75 min) is refused and told to move the date.

#### REQ: provider-early-close

Coordinator's proposal, not owner-approved.

Every early close — a host's End, the end of the wrap-up, the host absent for 10 minutes, or not live at planned + 60 minutes — sets the room's expiry to now and stops streaming and recording. Nobody deletes rooms; the provider ends them at expiry, so an early close must actively shorten that expiry.

Example: a host presses End at 20:30; the room's expiry becomes 20:30 and the stream and any recording stop, instead of running until the original expiry.

The backstop when only the provider's limits act: the room opens no earlier than planned − 30 minutes and its expiry is never set later than planned + 60 minutes (latest go-live) + 4 h (maximum grant) + 2 minutes (wrap-up) = planned + 5 h 02 min, so room occupancy is at most 332 minutes. Streaming is at most 242 minutes (4 h + 2 min). Recording, counted for the whole 332 room minutes, adds 332 × $0.01649 = $5.47. At list rates that is $13.28 of participant minutes (10 × 332 × $0.004) + $3.63 of streaming (242 × $0.015) = **$16.91** without recording, and **$22.38** with recording — about 15.80 EUR, or 20.92 EUR with recording, at ≈ 1.07 USD per EUR. The unbounded forgotten room, by contrast, costs $33.12 per day and $993.60 per month.

### Screens and moments

#### REQ: moment-display

Coordinator's proposal, not owner-approved.

What the host board and the audience page show at each moment. The audience page uses the show's existing public states: before go-live it shows the question list and the "Starts in …" countdown, and a host's End goes through "ending" for about a minute before "ended".

| Moment | Host board | Audience page |
|---|---|---|
| Room open, not yet live | "Not live" state with a Go-live control; the length clock is not running. | The usual pre-show page: the question list ("Questions so far · by votes") and the countdown "Starts in …". No separate waiting screen is added. |
| Go live | Clock starts at 0:00 and counts toward the 2 h included limit. | Live. |
| 10 minutes before the limit | Warning "10 minutes left" plus the Extend offer (30 min for 4 EUR) — but no offer when no block is left (the limit is already 4 h). | No change; no countdown is shown. |
| 2 minutes before the limit | Warning "2 minutes left"; the Extend offer is closed. | No change. |
| At the limit | 2-minute wrap-up starts; the host sees the wrap-up countdown. | No countdown; the audience keeps watching during the wrap-up. |
| End of wrap-up | The show ends exactly as a host's End: the public state goes "ending" for about a minute, then "ended". | "Ending" (final count pending), then "ended". |
| Extension accepted | The clock's limit moves forward 30 minutes; warnings re-arm for the new limit. | No change; the audience is not told. |

Example: at 10 minutes left the host board warns and offers Extend while the audience page shows the show unchanged; at the end of the wrap-up the audience sees "Ending", then "Ended".

#### REQ: host-absence-during-wrap-up

Coordinator's proposal, not owner-approved.

Once the wrap-up has started, the host-absence rule does not cut it short. The wrap-up runs its full 2 minutes, then the show ends and everyone is disconnected together.

Example: a host who disconnected at limit − 9 minutes does not have the wrap-up cut at limit + 1 minute; the wrap-up finishes and the on-air caller is disconnected at its end.

#### REQ: join-token-reconnect

Coordinator's proposal, not owner-approved.

A person who reconnects after their join token expired needs a fresh join token from the server while the room is open. A short-lived token is never reused.

Example: a host whose network dropped for 3 minutes asks the server for a new token and rejoins; the expired token cannot be replayed.

#### REQ: extension-authorization

Coordinator's proposal, not owner-approved.

Only the show's host, or a Space owner or admin, sees the Extend offer and may request an extension; a moderator sees no offer. The refusal statuses match the existing routes: an unsigned caller, a wrong-Space caller and a non-member get the same 404 "show not found" as the staff routes, byte for byte; an authorized role that lacks permission gets 403. Whether a host who is not an owner or admin may charge, and whose payment method is charged, is an owner decision (Decision 7).

Example: a moderator's host board shows no Extend offer; a signed-out caller asking to extend gets 404 "show not found".

#### REQ: public-live-no-leak

Coordinator's proposal, not owner-approved.

The public `GET board/{code}/live` response must not include `limitAt`, `wrapUpAt`, or any extension field. The audience is never told the limit or that an extension happened.

Example: the live answer carries the state and the question list only; the host board, not the public route, carries the limit and the wrap-up time.

#### REQ: unused-time-not-refunded

Coordinator's proposal, not owner-approved.

Unused included or extended time is not refunded pro-rata. The approved "delivered after 10 minutes live" rule still applies: a show that never delivered still gets its existing non-delivery refund.

Example: a host who ends 10 minutes into a 2-hour show gets no refund of the unused 1 h 50 m, and a show that went live for less than 10 minutes still follows the existing non-delivery refund rule.

#### REQ: cancelled-show-not-counted

Coordinator's proposal, not owner-approved.

A show cancelled before going live is not counted by the per-day guard.

Example: a show cancelled before go-live does not count toward the day's 3 shows.

#### REQ: per-day-time-zone

Coordinator's proposal, not owner-approved.

"Per day" is UTC unless the account has a time zone, in which case the account's zone is used.

Example: an account in Berlin has its daily guard reset at Berlin midnight; an account with no zone resets at UTC midnight.

#### REQ: caller-at-limit

Coordinator's proposal, not owner-approved.

A caller on air at the limit stays on through the 2-minute wrap-up and is disconnected with everyone else at its end.

Example: a caller on air at the limit is not cut early; they get the same 2-minute wrap-up and are disconnected at its end.

## Decisions for the owner

Each item below is a place where the approved rules leave a case open or pull against each other. The resolution is written above as "Coordinator's proposal, not owner-approved"; the owner decides here.

### Decision 1: what "per account" means for the daily guard

**Context:** The guard is "at most 3 video shows per account per day" (the owner dropped the 8 show-hours rule and put extensions outside the guard on 2026-11-16). AskStage scopes shows and its daily creation counter to a Space, several admins can act in one Space, and one user can own several Spaces, so "per account" needs a subject.

**Options:**
- (a) Per Space. Trade-off: matches how shows and counters are stored today and needs no new record; a user with several Spaces gets 3 shows in each.
- (b) Per paying user, across all their Spaces. Trade-off: closer to "one person cannot run up cost", but needs a per-user counter (a new stored record, which needs its own approval) and is unclear when another admin pays.
- (c) Both: 3 per Space and a higher cap per user. Trade-off: the tightest, and the most to build and explain.

**Default if not decided:** (a) per Space.

### Decision 2: a video show not live 60 minutes after the planned time

**Context:** The room closes at planned + 60 minutes, but the existing no-start rule keeps the show "scheduled" for 24 hours. Either going live later opens a fresh room, or a video show cannot go live after planned + 60 minutes.

**Options:**
- (a) A video show cannot go live after planned + 60 minutes; the organiser moves the date first, which moves or replaces the room.
- (b) Going live later opens a fresh room bounded by the new go-live.
- (c) Leave it undefined and rely on the provider's pre-live expiry.

**Trade-offs:** (a) is simple and cheap but adds one rule the host must learn; (b) is more forgiving but reopens the pre-live cost; (c) risks a live show cut off by the room's pre-live expiry.

**Default if not decided:** (a).

### Decision 3: the honest margin at the lowest price

**Context:** A legitimate unextended 9 EUR show with 10 people, the full 90-minute pre-live and streaming costs $10.31 ≈ 9.64 EUR — more than the ≈ 8.50 EUR net and the 9.00 EUR gross; with recording it is $13.81 ≈ 12.90 EUR. The typical show (5 people, on time, no recording) costs ≈ 3.99 EUR and is profitable.

**Options:**
- (a) Accept a bounded loss on the worst legitimate 9 EUR show and document it.
- (b) Give the lowest price a smaller room (fewer than 10 people).
- (c) Shorten the pre-live window below 30 minutes.
- (d) Count backstage people against a lower participant cap at the lowest price.

**Trade-offs:** (a) changes no approved number and is cheapest to build; (b), (c) and (d) lower the worst-case cost but change an owner-approved number (room-size 10, the 30-minute open) or add per-price complexity.

**Default if not decided:** (a) accept a bounded loss.

### Decision 4: capping free text shows at 6 hours

**Context:** Today the dating routes accept up to a week (10,080 minutes) for a text show, pinned by `TestSetShowDate_Refusals`. Capping text shows at 6 hours is a breaking change for the planning routes.

**Options:**
- (a) Cap text shows at 6 hours for new dates and date changes; existing longer shows keep their date until changed.
- (b) Keep the week for text shows; only video shows get the 4-hour cap.
- (c) Cap text shows at 6 hours and clamp existing longer shows to 6 hours.

**Trade-offs:** (a) is a clean new rule but refuses date changes on existing longer shows until they are shortened; (b) avoids the breaking change but leaves text shows able to plan a week; (c) silently changes stored plans.

**Default if not decided:** (b) — no text cap; video only.

### Decision 5: a time cap for recording

**Context:** Recording is off unless asked, but when asked it must be bounded like streaming, or a forgotten recording runs for the whole room time. The stream `maxDuration` does not stop cloud recording.

**Options:**
- (a) Cap recording at the granted limit plus 2 minutes (the same maximum as streaming).
- (b) Cap recording at the whole room time (pre-live plus limit plus wrap-up).
- (c) No product cap; rely on the provider's own recording limit (the report found none confirmed).

**Trade-offs:** (a) is cheapest and simplest; (b) captures the pre-live portion the host may want but raises the worst-case recording cost to the whole room time; (c) unbounds the recording.

**Default if not decided:** (a).

### Decision 6: which shows count, and which day owns them

**Context:** The 3-show cap's subject ("a video show") is not defined for a show whose room closed at planned + 60 minutes but is still "scheduled" for 23 more hours, nor for a show that spans midnight, nor when an account changes time zone mid-day (a time-zone edit resets the daily window on demand).

**Options:**
- (a) A show counts when it goes live; a never-live show counts nothing; the day that owns a show is the day it goes live in the account's zone; time-zone edits never move the boundary retroactively.
- (b) A show counts when published; a show planned across midnight is owned by the day it starts.
- (c) Leave the boundary to the account's current zone on each request.

**Trade-offs:** (a) is the least bypassable and the most predictable; (b) is simpler but counts cancelled-before-live shows; (c) is simplest but is reset on demand by editing the zone.

**Default if not decided:** (a).

### Decision 7: who may buy an extension, and whose payment method pays

**Context:** The host board serves both the host and moderators, and a host need not be a Space owner or admin, while billing and planning routes admit only owners and admins. The spec does not say who may charge the 4 EUR or whose payment method is charged.

**Options:**
- (a) Only a Space owner or admin (or a host who is one) may buy an extension, charging the Space's payment method.
- (b) The host may buy an extension via their own Paymentus checkout, whoever they are.
- (c) Moderators may also buy, on the Space's method.

**Trade-offs:** (a) matches today's billing routes and is the least surprising; (b) is more flexible during a live show but adds a per-person checkout; (c) widens who can spend the Space's money.

**Default if not decided:** (a).

## Acceptance Criteria

### AC: included-length-2h

**Requirements:** show-length-limit#req:included-length

With a fake clock, a live video show at any price level reaches its limit exactly 120 minutes after go-live.

### AC: extension-blocks-4eur

**Requirements:** show-length-limit#req:extension, show-length-limit#req:extension-idempotency, show-length-limit#req:extension-cutoff

Each confirmed 30-minute extension advances the limit by 30 minutes, to at most 240 minutes after go-live, and charges 4 EUR. A 5th block, an extension before go-live, an extension requested during the wrap-up or after End, an unconfirmed payment, and a charge settled at or after limit − 2 minutes all leave the limit unchanged; a charge confirmed for any such refused extension is handed back through Paymentus (see the extension-refund criteria).

### AC: warnings-wrap-up

**Requirements:** show-length-limit#req:warnings-and-wrap-up

With a fake clock, the host board shows the extension-offering warning at limit − 10 minutes and a warning at limit − 2 minutes, and shows no Extend offer when the limit is already 4 hours. At the limit a 2-minute wrap-up runs with no audience countdown, then streaming stops and all participants are disconnected exactly as on a host's End.

### AC: room-cap-10

**Requirements:** show-length-limit#req:room-size

A room is created with `max_participants` = 10 and the read-back confirms 10; the fake provider refuses an 11th connection.

### AC: recording-off-default

**Requirements:** show-length-limit#req:recording-off

A room created without the host asking for recording has recording off at the provider, and one created after the host asks has recording on with an explicit maximum (see `AC: provider-stream-max`).

### AC: idle-timeouts

**Requirements:** show-length-limit#req:idle-rules

A room's `nbf` = planned start − 30 minutes. With a fake clock, 10 consecutive minutes of host absence during a live show ends the show (`state = ended`), the room closes at planned + 60 minutes if the show has not gone live and the show stays `scheduled`, and a disconnect shorter than 10 minutes followed by a reconnect resets the absence timer.

### AC: per-day-guard

**Requirements:** show-length-limit#req:per-day-guard

The 4th video show of a day is refused with a limit-exceeded error, free text shows are unaffected. A show extended up to 4 hours counts as one show, and an extension is never refused by the guard.

### AC: provider-backstop

**Requirements:** show-length-limit#req:enforcement-two-layers, show-length-limit#req:provider-expiry, show-length-limit#req:provider-prelive, show-length-limit#req:provider-stream-max

Split by lifecycle call, each asserting AskStage's outbound parameters and read-backs:
- Room create: `nbf` = planned − 30 min, `exp` = planned + 60 min, `eject_at_room_exp` on, `max_participants` = 10, and no token-level `eject_after_elapsed` or `eject_at_token_exp`.
- Token mint: the join token is valid for joining for at most 2 minutes.
- Go-live: `exp` is set to `go-live + granted limit + 2 min` and read back; on a mismatch the show does not go live.
- Stream start: `maxDuration` = remaining granted time + 2 min, and a restart passes the remaining time.

With our clock disabled, the room is still forcibly ended by the provider at expiry.

### AC: planned-length-caps

**Requirements:** show-length-limit#req:planned-length-cap, show-length-limit#req:text-length-cap

The routes refuse a video show planned longer than 4 h, accept 4 h 00 min, and — once Decision 4 approves it — refuse a text show planned longer than 6 h and accept 6 h 00 min. `set_show_date` and `change_show_date` check the pair (level, length) inside their transaction, after the planner and the show read, so a non-owner still gets 404 `show_not_found`; `edit_show` refuses switching a dated plan to video when its stored length exceeds 4 h; `publish_show` (and the future video publish) refuses a video plan longer than 4 h.

### AC: planned-length-screen

**Requirements:** show-length-limit#req:planned-length-screen

The video plan's length dropdown offers 15 to 240 minutes, the text plan's offers those plus 300 and 360 minutes, a stored length outside the list is still shown, and saving a length over the level's cap is refused.

### AC: clock-go-live

**Requirements:** show-length-limit#req:clock-starts-at-go-live

A show whose room opened 30 minutes early and went live at the planned time reaches its limit 120 minutes after go-live, not 90 minutes after go-live.

### AC: pre-live-bounded

**Requirements:** show-length-limit#req:pre-go-live-bounded

A participant cannot join before planned − 30 minutes, and a room whose show is not live at planned + 60 minutes is closed.

### AC: extension-expiry-fallback

**Requirements:** show-length-limit#req:provider-expiry

Each confirmed extension first sets the room expiry to the absolute `go-live + granted limit + 2 min` and reads it back; if that call fails, the extension is not granted, the limit does not advance, and AskStage requests Paymentus to refund the confirmed charge by its identity.

### AC: no-refund

**Requirements:** show-length-limit#req:unused-time-not-refunded

Ending a show before its limit produces no pro-rata refund of unused time (Paymentus is not asked to refund unused time); a show that went live for less than 10 minutes still follows the existing non-delivery refund rule.

### AC: moment-display-table

**Requirements:** show-length-limit#req:moment-display

At each moment in the table, the host board and audience page show exactly the table's content, including the pre-show question list and countdown, and the "ending" then "ended" states at the end.

### AC: cancelled-not-counted

**Requirements:** show-length-limit#req:cancelled-show-not-counted

A show cancelled before go-live leaves the account's daily video-show count and show-hours unchanged.

### AC: per-day-zone

**Requirements:** show-length-limit#req:per-day-time-zone

The per-day guard's day boundary is the account's time zone when one is set, and UTC otherwise.

### AC: caller-at-limit

**Requirements:** show-length-limit#req:caller-at-limit

A caller on air at the limit remains connected through the 2-minute wrap-up and is disconnected at its end with everyone else.

### AC: extension-idempotent

**Requirements:** show-length-limit#req:extension-idempotency

Applying the same Paymentus charge ID twice advances the limit by 30 minutes once.

### AC: extension-one-unsettled

**Requirements:** show-length-limit#req:extension-one-unsettled

While one extension charge is unsettled, a second Extend is refused and no second charge is created.

### AC: extension-cutoff

**Requirements:** show-length-limit#req:extension-cutoff

A charge confirmed at or after limit − 2 minutes is refused and handed back, and the Extend offer is closed at limit − 2 minutes on the screen.

### AC: extension-refund-provider-fail

**Requirements:** show-length-limit#req:extension-refund

When a confirmed charge's provider expiry call fails, the limit does not advance and AskStage requests Paymentus to refund that charge by its identity.

### AC: extension-refund-late

**Requirements:** show-length-limit#req:extension-refund

When a confirmed charge settles after the show ended or past the cutoff, the limit does not advance and AskStage requests Paymentus to refund that charge.

### AC: extension-refund-block-limit

**Requirements:** show-length-limit#req:extension-refund

When a confirmed 5th block (or a block past the 4-hour cap) is charged, the limit does not advance and AskStage requests Paymentus to refund that charge.

### AC: provider-expiry-go-live

**Requirements:** show-length-limit#req:provider-expiry

Going live sets the room expiry to `go-live + 2 h 02 min` and reads it back; on a mismatch, go-live is refused and streaming does not start.

### AC: provider-expiry-extension

**Requirements:** show-length-limit#req:provider-expiry

Each accepted extension sets the room expiry to the absolute `go-live + granted limit + 2 min`; setting the same value twice leaves it unchanged.

### AC: provider-prelive

**Requirements:** show-length-limit#req:provider-prelive

A room for a 19:00 show is created with `nbf` = 18:30 and `exp` = 20:00, and the provider closes it at 20:00 if the show has not gone live.

### AC: provider-stream-max

**Requirements:** show-length-limit#req:provider-stream-max

Streaming and any requested recording start only at go-live, each with an explicit maximum of the remaining granted time plus 2 minutes; a restart passes the remaining time, not the full maximum.

### AC: provider-date-change

**Requirements:** show-length-limit#req:provider-date-change

Changing a show's date moves or replaces the room's `nbf` and expiry to the new planned time, and go-live is refused after planned + 60 minutes without a date move.

### AC: provider-early-close

**Requirements:** show-length-limit#req:provider-early-close

Each early close (host End, wrap-up end, host absent 10 minutes, not live at planned + 60 minutes) sets the room expiry to now and stops streaming and recording.

### AC: host-absence-wrap-up

**Requirements:** show-length-limit#req:host-absence-during-wrap-up

A host disconnected at limit − 9 minutes does not cut the wrap-up short; it runs its full 2 minutes and everyone is disconnected at its end.

### AC: join-token-reconnect

**Requirements:** show-length-limit#req:join-token-reconnect

A person whose join token expired gets a fresh token from the server while the room is open, and the expired token cannot rejoin.

### AC: extension-authorization

**Requirements:** show-length-limit#req:extension-authorization

A moderator's host board shows no Extend offer; an unsigned caller, a wrong-Space caller and a non-member get 404 `show_not_found`, and an authorized role without permission gets 403.

### AC: public-live-no-leak

**Requirements:** show-length-limit#req:public-live-no-leak

The public `GET board/{code}/live` response contains no `limitAt`, `wrapUpAt` or extension field.

## Existing code to reuse

Facts read on 2026-11-16 (origin/main of each repository; not re-verified by running anything).

- **One server-side video client exists**, for CommittedMe mentorship (`commitius`, `backend/daily4commitius`). It already creates private rooms with an expiry, forced ejection at expiry, a participant cap, unique user IDs and recording explicitly off, and it reads the room back to check each property. It has a call that moves a room's expiry (an absolute update followed by a read-back), which is what an extension needs, and a call that removes a person. It never deletes rooms: the provider ends them at expiry. It has no idle or empty-room handling.
- **The shared meeting client library** (`@sneat/ext-meeting`) only joins a room with a URL and a token from the server; it creates nothing.
- **AskStage has no video room code.** The room slices should reuse or lift the existing client rather than write a second one (the Videoroomius program); where the client lives after that is a decision for those slices, not for this feature.
- **Presence metering** exists there in three forms (signed webhooks, presence polling, historical reconciliation). The idle rule "host not connected for 10 minutes" needs a presence signal; which one is an open question below.
- **No charge is tied to a show length today.** The payment specification's only time rule is the approved "delivered after 10 minutes live" threshold for refunds, which AskStage evaluates. An extension is a new, separate charge through Paymentus.
- **Prices** (the live pricing page and its source file agree): 9, 19, 29, 39, 49 and 59 EUR per show by audience size, "same features at every size". The page states no length limit; adding "2 hours included" to it is a change to a public page and needs the owner's word.

## Build Split

Buildable now, without a video room:

- The planned-length caps on the planning routes and screens: video ≤ 4 h, text ≤ 6 h (the text cap only once Decision 4 approves it).
- The limit rules as a small pure package with tests (a fake clock, no provider): included length, extension count and cost, warning times, wrap-up start, room-expiry arithmetic, and the per-day guard counting. The room slices will call this package.

Waits for the video-room slices (everything touching the provider), and for Paymentus's refund contract:

- Creating rooms with `nbf`, `exp`, `eject_at_room_exp`, `max_participants`; short-lived join tokens with no token-level timer; the explicit stream and recording maxima; moving room expiry on extension and reading it back; the watchdog; the host-board warnings and wrap-up; disconnect; per-day guard enforcement where a room is created; and the extension charge and its refund path through Paymentus.

## Out of Scope

- Changing any live price. The existing show prices are unchanged; the 4 EUR extension block is a new charge handled by Paymentus.
- The host-hosted (self-hosted) mode, tracked as the idea `askstage-self-hosted-shows` in the strategy repository.
- Recording retention.

## Open Questions

- Which presence signal drives the idle rule (webhooks, polling, or both), and how late it may be.
- Confirm with the provider whether there is any account-level spending cap or usage alert, and whether streaming keeps billing with nobody connected. The report could not confirm either.
- VAT treatment of the extension charge: it follows the existing decision for charges — do not re-open that decision.
- Whether the ≈ 8.50 EUR net after payment fees is right (confirm the payment-fee figure).

The owner decisions above (Decisions 1 through 7) are open until the owner answers them.

---

*This document follows the https://specscore.md/feature-specification*
