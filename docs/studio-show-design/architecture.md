# Architecture: Studio, public show and discovery (2026-11-19)

Facts come from code at qnastage `a5def01`, #115 head `3ea191d`, meetingus `backend/daily4meetingus/{stream.go,client.go}`, and the scratchpad `daily-verification.md` (Daily facts; spikes S1–S7, F-S1–F-S4). This document proposes no new subsystem: it builds on #115 (routing), #121 / sneat-firebase#119 (stream picture, videostreaming channel) and #123 (stream adoption).

## 1. Routes: before and after

Rulings applied: R1, R2, R2b (no redirects), R2c/R2d, AP-1, AP-2 and "Rule: canonical is /shows/" (CAN-1): `/shows`, `/show` and `/show/` redirect (308) to `/shows/`. The MVP session builds that redirect and the canonical in its own qnastage PR.

| Path today (main)                                            | Component                                                       | After (MVP, Phase A)                                                                                                                     | Note                                                                                               |
| ------------------------------------------------------------ | --------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| `/` → `/app`                                                 | redirect                                                        | unchanged                                                                                                                                | landing worker owns the bare root                                                                  |
| `/app`                                                       | `QnastageHomePageComponent` (code entry)                        | unchanged                                                                                                                                |                                                                                                    |
| `/{code}`                                                    | `PlannedShowPageComponent` (canMatch) / `AudiencePageComponent` | **`/show/{code}`**                                                                                                                       | old path → 404, no redirect (R2b)                                                                  |
| `/{code}/edit`                                               | `EditShowPageComponent`                                         | **`/studio/show/{code}/edit`** (P-2)                                                                                                     | #115 puts it at `/show/{code}/edit`: move it                                                       |
| `/follow-up/{code}`                                          | `FollowUpPageComponent`                                         | **interim: stays a real route** (#115 (merged 099d454)) until the room is embedded in `/show/{code}` (R1); then removed with no redirect |                                                                                                    |
| `/shows`                                                     | `MyShowsPageComponent` (plannerGuard)                           | **`/studio`**                                                                                                                            | R2. Stays My shows until the Studio move lands (R5); then 308 → `/shows/` (CAN-1)                  |
| `/shows/new`                                                 | `NewShowPageComponent`                                          | **`/studio/show/new`**                                                                                                                   | R2                                                                                                 |
| `/host`                                                      | `HostEntryPageComponent`                                        | folded into `/studio` (P-3, AP-1)                                                                                                        |                                                                                                    |
| `/host/{code}`                                               | `HostDashboardPageComponent`                                    | **`/studio/show/{code}`**                                                                                                                | R2                                                                                                 |
| —                                                            | —                                                               | **`/shows`, `/show`, `/show/` → 308 → `/shows/`**                                                                                        | R2c/R2d, CAN-1; `/show` redirect in #115 (merged 099d454); 308 + canonical in the MVP session's PR |
| —                                                            | —                                                               | **`/shows/`**                                                                                                                            | canonical; "Find a show" code-entry page (AP-2, A5)                                                |
| —                                                            | —                                                               | `/shows/live`, `/shows/upcoming`                                                                                                         | Phase C (P3)                                                                                       |
| `/videostreaming/channels`                                   | saved keys (#121)                                               | candidate `/studio/channels` (Proposed, not ruled)                                                                                       | it has no ID, so R1 doesn't force a move                                                           |
| `/checkout`, `/purchases`, `/my`, `/signed-out`, auth routes | —                                                               | unchanged                                                                                                                                |                                                                                                    |
| —                                                            | —                                                               | `/youtube/@{handle}` → `/show/{code}` or `/youtube/@{handle}/profile`; `/youtube/@{handle}/profile`; later `/twitch/@{name}`             | **MVP** (R6c); storage AP-6b/6d; both redirects are convenience redirects                          |
| `/dev/show-design`                                           | mocks                                                           | dev only (`isDevMode()` plus localhost canMatch)                                                                                         | dropped from production builds                                                                     |

**Collision check.** `SHOW_CODE_PATTERN = /^[2-9bcdfghjkmnpqrstvwxz]{6}$/` (`libs/.../audience/question-form.ts:70`). It matches the backend `ShowCodeAlphabet = "23456789bcdfghjkmnpqrstvwxz"` (`backend/const4qnastage/collections.go:66`, validated in `facade4qnastage/ids.go:64`). #115's `codeParams` lowercases the segment before testing it.

| Static segment                                         | Sibling of                                | Fails the pattern because                                                                                                | Safe |
| ------------------------------------------------------ | ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ | ---- |
| `new`                                                  | `/studio/show/{code}`                     | 3 chars, has a vowel                                                                                                     | yes  |
| `live`, `upcoming`                                     | `/shows/{…}` (no dynamic sibling planned) | length, vowels                                                                                                           | yes  |
| `edit`                                                 | `/studio/show/{code}/edit`                | it is a 3rd segment, not a code                                                                                          | yes  |
| `studio`, `shows`, `show`, `host`, `app`, `dev`, `my`  | root                                      | vowels and/or length                                                                                                     | yes  |
| `youtube`, `twitch` (R6c MVP; `twitch` later)          | root                                      | 7 / 6 chars with vowels (`twitch` has `i`)                                                                               | yes  |
| `@{handle}` in `/youtube/@{handle}`, `/twitch/@{name}` | 2nd segment                               | starts with `@`, which is outside the code alphabet; handles are matched by a dedicated matcher requiring the `@` prefix | yes  |
| `profile` in `/youtube/@{handle}/profile`              | 3rd segment                               | static; a handle always begins with `@`, so it can never be `profile`                                                    | yes  |

Rule to keep: **every static path word must contain a vowel or have a length other than 6.** P-4 adds a spec that loops over the static siblings. `/shows` (discovery) and `/show/{code}` (one show) are different first segments, so they can't collide. Edge: `deploy/qnastage-app/worker.mjs` `pages` (lines 13–27) and `showRoute` (line 29) must change in the same release. Per the worker header, ship the app page **before** the edge list changes. The new regex is `^/(?:show/${code}|studio/show/${code}(?:/edit)?)$`, plus `/studio`, `/studio/show/new`, `/shows`, `/show`. Remove `/host` and `/shows/new`; `follow-up` goes once the embed lands.

**Link sweep (X1).** With no redirects, every emitted `qnastage.tv/{code}` is a dead link. Fix them in one commit:

- backend `streamMark()` (`stream_channels.go:408`) and its tests
- `show-meta.ts:49`
- `audience-page.component.ts:533` and `.html:103`
- `planning-dialogs.ts:27,52`, `planning-actions.ts:25`
- `my-shows-page`, `planned-show-page`, `host-dashboard-page.html:151`
- the home parser `qnastage-home-page.component.ts:20`, which must accept `qnastage.tv/show/{code}`

The founder must confirm that D7's "short address" goes (A2).

```mermaid
flowchart LR
  subgraph Public["Audience (anonymous OK)"]
    S0["/shows, /show, /show/"] -->|308 convenience redirect, CAN-1| SH["/shows/ Find a show"]
    SH -.P3.-> SL["/shows/live"] & SU["/shows/upcoming"]
    SP["/show/{code}\nplayer + board + embedded follow-up room"]
  end
  subgraph Studio["Studio (signed in, role-checked)"]
    ST["/studio\n(My shows)"] --> SN["/studio/show/new"]
    ST --> SC["/studio/show/{code}\nstate-adaptive dashboard"]
    SC --> SE["/studio/show/{code}/edit"]
  end
  SC -- "share link" --> SP
  X["/{code}, /follow-up/{code},\n/host/{code}, /shows/new"]:::dead
  classDef dead stroke-dasharray:4,color:#999
```

## 2. State separation and who writes what

All writes go through sneat-go endpoints (`SneatApiService` → `qnastage/...` handlers in the `backend/api4qnastage` module, wired into sneat-go). Clients never write Firestore. Realtime reads come from the public stamp `ext/qnastage/showStamps/{stampID}` (`watchStamp` in `audience-source.ts`), followed by a versioned board fetch.

| Domain                   | Holds                                                                                                                                                                                                                                                                 | Owner / store                                                                                                                       | Writers (via endpoint)                                                 | Readers                                      |
| ------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------- | -------------------------------------------- |
| Show / session           | title, agenda, code, schedule (Calendarius happening, same ID), `ShowState` planning→scheduled→live→ending→ended/cancelled, visibility (`unlisted` default, opt-in `public`, AP-6d), `stream.watch[]` (WS-1), `level.kind`, roles (Calendarius participants), viewers | qnastage `spaces/{space}/ext/qnastage/shows/{showID}` plus Calendarius; slug claim `ext/qnastage/slugNamespaces/show/claims/{code}` | Studio (host/admin): create/edit/publish/start/end                     | Studio, public page (public projection)      |
| Production control       | on-air list (`CallInTurnStage.OnAir []string`), call-in turn, submissions open/paused/closed, question queue, presenting                                                                                                                                              | qnastage facade over the **Meetingus prepared stage API** (`call_in_turn_ports.go`, L41)                                            | Host/moderator commands; caller consent                                | Studio; public page via stamp → board        |
| Daily composition config | channel, saved destinations (write-only keys, encrypted, `/ext/videostreaming/...`), orientation(s), background choice, mark, footer band, (future) captions                                                                                                          | videostreaming module (#121, sneat-firebase#119 server-only rules) plus `stream` fields on the show (`verticalStatus`)              | Studio go-live panel → backend → `daily4meetingus` driver (`layoutOf`) | Daily only (keys never return to the client) |
| Audience interaction     | questions, votes, boosts (credit reservations, L33), video clips, (future) polls                                                                                                                                                                                      | qnastage board plus Paymentus for money (`rule:money-belongs-to-paymentus`)                                                         | audience (anonymous or signed in)                                      | everyone via the board                       |

Studio is a view and controller over these domains. Nothing lives in the browser tab: backstage membership is the Meetingus room plus stage state, so closing Studio doesn't change who is on air (R1: "refresh page and land whenever it is assigned").

```mermaid
flowchart TB
  StudioUI["/studio/show/{code}"] -->|commands| API["sneat-go endpoints\n(qnastage module)"]
  ShowUI["/show/{code}"] -->|ask, vote, boost, call-in| API
  API --> ShowRec[("show + Calendarius")]
  API --> Stage[("Meetingus stage\nOnAir, turn")]
  API --> Board[("question board")]
  API --> Pay[("Paymentus wallet")]
  API --> VS[("videostreaming channel\nencrypted keys")]
  API -->|stamp bump| Stamp[("ext/qnastage/showStamps")]
  Stamp -.onSnapshot.-> StudioUI & ShowUI
  API -->|start/update layoutOf| Daily["Daily live-streaming\n(daily:baseline)"]
  Daily -->|rtmpUrl array| YT["YouTube 16:9"] & TW["Twitch 16:9"]
  Daily -->|2nd instance| YTV["YouTube vertical 9:16"]
```

## 3. Embedded playback: provider adapter (MVP Phase A, A12; AP-4)

AP-4 ("No, F025 = player on show page") makes the player MVP and supersedes L07 and R6.12 for watching (X10).
PL-1 ("Player first, link kept (Recommended)") puts the player on top and keeps the link-out (A13) below it.

The interface is `PlaybackProvider { id: 'youtube'|'twitch'; available(show): boolean; embed(el, {muted, autoplay}): Handle; status$: live|offline|unavailable|blocked }`. Each provider needs a public watch identity: a YouTube **video ID** (the `live_stream?channel=` form is undocumented and misses unlisted streams) and a Twitch channel login. Keys are write-only, so these live in the new non-secret field `stream.watch[]` on the show (WS-1, "Approve, host pastes (Recommended)"). The host pastes the YouTube watch URL in Studio (the backend parses the 11-character ID) and types the Twitch channel. A YouTube live video keeps its ID as the replay, so the same entry feeds the question clip (§12). Shape and `Validate()` rules: phased-plan.md.

- **YouTube:** `/embed/{videoId}?autoplay=1&mute=1&playsinline=1`, `allow="fullscreen"`. Channel embed eligibility and "Allow embedding" apply; errors 101/150 mean embedding is disabled, so show the link-out.
- **Twitch:** the `parent` param is required, set to the bare host of every serving domain (`qnastage.tv`, and `localhost` for dev), and the page must be HTTPS. Minimum size 400×300. Events: `ONLINE`, `OFFLINE`, `PLAYBACK_BLOCKED` (blocked → link-out).
- **Autoplay:** muted only (browsers block sound); a tap unmutes.
- **Precedence (P-7):** `?stream=` (if available), then the stored viewer preference (localStorage, try/catch), then the creator default, then the first available. One available stream means no selector. Two means tabs; three or more means a dropdown. Switching uses `router.navigate([], {queryParams:{stream}, queryParamsHandling:'merge', replaceUrl:true})`. The player is a child component keyed by provider, so board, poll and draft state live in page-level services and survive the switch. Playback never switches on its own.
- **Delay:** the video lags the realtime board (§5). The MVP shows a "video lags ~N s" hint and adds no board delay.
- Interactivity lives **only on the QnAStage page**. Broadcast pixels on YouTube/Twitch are never clickable. Graphics there (mark, QR, results) are information only.

**Cost and risk (A12, M–L, 3–5 days; spike S6 first):**

| Item              | MVP choice                                                                | Risk                                                           |
| ----------------- | ------------------------------------------------------------------------- | -------------------------------------------------------------- |
| Live video ID     | Host pastes the watch URL (shared with B1); Data API / OAuth lookup later | A host forgets: Studio warns, the page shows only the link-out |
| Twitch channel    | Host types the channel name                                               | Nothing checks it against the RTMP key                         |
| `?stream=`        | URL > preference > creator default                                        | Low                                                            |
| Delay vs board    | "Video lags ~N s" hint; no board delay                                    | A viewer sees a question on the board before hearing it        |
| Embed eligibility | 101/150 or `PLAYBACK_BLOCKED` → link-out; muted autoplay                  | Some creators disable embedding                                |
| Twitch `parent`   | `qnastage.tv` over HTTPS (`localhost` in dev)                             | Preview hosts need their own `parent` value                    |
| B1 interaction    | Link-out kept below the player, for chat and full screen, and as fallback | None (PL-1)                                                    |

## 4. Audio isolation

- Proven: `layoutOf` sends `participants{video: ids, audio: ids}` on **every** start and update (`stream.go:226`). `Validate` rejects an empty on-air list. Rehearsal (2026-11-19, 14 updates): a removed caller was gone in about 0.2 s, and the private room was never heard. One room is enough, and no separate backstage room is needed.
- Residual risks:
  1. Acoustic bleed through an on-air guest's speakers. Mitigation: on-air clients unsubscribe from (or mute) the audio of backstage-only sessions, plus a headphones prompt. Spike S5.
  2. A future code path omits `participants`, and Daily resets to `*` (everyone). P-6: `layoutOf` stays the single builder, with a test asserting `layout.participants.audio` in every body.
  3. Clips and screen-share follow their owner's session (Sheet V6).
  4. Optional: `canSend:["video"]` for backstage-waiting people, only if (1) turns out to be real.

## 5. Stream delay versus interaction

The YouTube delay is under 5 s (Ultra-low), under 10 s (Low) or about 15–30+ s (Normal). Twitch is about 2–5 s. The delay differs per viewer. Rules for any future poll or timed question:

- open and close on stream time
- the server close happens at T_close + max expected delay (10 s for Low, 30 s for Normal)
- results go on air only after that
- recommend the YouTube Low/Ultra-low setting in the go-live checklist

Optional extra: a burned-in toast or text marker with an id, to measure delay end to end. Twitch `getPlaybackStats().hlsLatencyBroadcaster` gives a per-viewer offset. YouTube has none. MVP questions and votes are not timed, so the MVP adds no board delay. With the embedded player (A12) it shows a "video lags ~N s" hint instead (Twitch: measured; YouTube: from the latency setting).

## 6. Stable link and QR

The MVP stable link is the **text mark** in the footer band. After the X1 fix (#115 lane) it reads `QnAStage.tv/show/{code} @handle` (≤40 runes, handle dropped first). One link serves every interaction, so there is never a per-poll QR. A QR in the broadcast (exploratory) has these options:

- a PNG in `session_assets`, which is **start-only**, so it must be declared in the start call and then toggled with `showImageOverlay` + `image.assetName`. It shares the `image.*` slot with the background, so test both together (S3).
- or a QR drawn inside a WebFrame page we host.

## 7. Multistream and cost

- One instance gets `rtmpUrl: [youtube, twitch]` (a documented array; same picture to both; `rtmpURLs` in `stream.go`). The portrait instance sends to the YouTube vertical key. That is 2 instances per room, the Daily default `max_streaming_instances_per_room`.
- YouTube dual format: the vertical feed must start **before** YouTube goes live, because it can't be added after.
- Not yet verified live: 2 destinations on one instance, whether one destination's failure is isolated, and whether 2 URLs bill 1× or 2× (S1).
- **Cost:** $0.015 per RTMP-encoded minute per instance, VCS included. A 60-min show is about $0.90 landscape only, or about $1.80 landscape plus portrait (assumes 2 URLs on one instance bill 1×; unverified).
- L38 caps a paid show at 2 destinations (the demo at 1).

## 8. Reliability, security, observability

- **Idempotency:** control commands carry request IDs (existing pattern, e.g. `rq-…` in api tests). Stage writes are one plan per transaction attempt (`CallInStageWrite`: "never reuse a plan across retries").
- **Ordering:** the draft notes [`VIDEO_START_END_FENCE.md`](../../scripts/VIDEO_START_END_FENCE.md) and [`VIDEO_ROOM_LIFECYCLE_CONTRACT.md`](../../scripts/VIDEO_ROOM_LIFECYCLE_CONTRACT.md) (from closed #63/#64) cover start/end fencing.
- **Recovery:** #123 (open) adopts a running Daily stream after a backend restart. A portrait failure leaves landscape live (lane contract). Destination retry is R8.8b, P1.
- **Reconnect:** the Studio and show pages rebuild from the stamp plus the board (stateless tab).
- **Key secrecy:** keys go only server to server in `rtmpUrl`. They are never stored in room `streaming_endpoints` and never logged; Daily error events truncate URLs to the host. Never move the stream start to the browser (daily-js exposes `rtmpUrl`). Still unknown: whether the Daily dashboard shows the URL (S7). sneat-firebase#119 makes videostreaming server-only in the rules.
- **AuthZ:** Studio routes keep `plannerGuard` and the host dashboard's in-page role check (Calendarius host/moderator). No new role system. Guests (R7.1a) get stage and room access only, not Studio.
- **Observability:** log `streamLog` (orientation, on-air count, overlay flag) without URLs. Surface Daily `live-streaming-started/-warning/-error` per destination as a Studio status line (low-cost addition 4).

## 9. Per-participant tile caption (R4, R4b)

**Data (proposed P-5; R4d):** the caption is stored on the existing per-show participant record (the Calendarius happening participant that already carries show roles: host, moderator, caller, viewer, L35 `show_contacts`). Not a new collection and not on `OnAir []string`, which would change the Meetingus stage contract. Fields: `caption.userLine?`, `caption.moderatorLine?`, `caption.agreedLine`, `caption.pending?` (proposed line + proposer), `caption.state` = `agreed` | `pending` | `rejected-by-user`, plus `updatedBy/At`. Default (R4b): with neither line set, the agreed line = display title (full name → user ID), note empty. Rules (R4d): the moderator setting a line makes it effective unless the user rejects it; a rejection sets `rejected-by-user` until either the moderator accepts the user's line or the user accepts the moderator's. Writes go through sneat-go endpoints (`set_caption` for both roles, `accept_caption`/`reject_caption`), each idempotent by request ID, and bump the show stamp so Studio and the guest see the state live. The public page reads only the agreed line, for on-air people.

- Fields: `caption.name?` (override) and `caption.note?` (≤ ~40 chars).
- Default name (R4b): the person's display title (full name, falling back to the user ID) from existing contact/profile data, resolved by the backend when it builds the layout.
- Studio writes it through a sneat-go endpoint (e.g. `set_participant_caption`). The public page reads it from the board projection, and only for people on air.

**Rendering (daily-verification "per-participant tile caption"):**

- Baseline `videoSettings.showParticipantLabels` is **one line, one shared style**. Its text comes from Daily `user_name`, which meetingus never sets today (`client.go` `entryTokenProps`: "No display name is ever sent"). Sending a name in the token is a **privacy decision** (other participants and webhooks would see it). No REST call renames a participant after join.
- Options:

| Option                                                                              | Fidelity                                                                                                                                               | Effort                                                                                         |
| ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------- |
| A. Token `user_name = "Alex T. — Founder of QnAStage.tv"` + `showParticipantLabels` | one line on every tile, no bold/regular split; changing it needs a new token or a client `setUserName`; privacy cost                                   | 0.5–1 d                                                                                        |
| B. Baseline banner (lower third): `banner.title` = name, `banner.subtitle` = note   | native two lines with a fade, updatable mid-stream; **one at a time**, on the frame rather than under a tile, so it suits single/featured speaker mode | ~0.5 d                                                                                         |
| C. `CustomOverlay.js` via `session_assets`                                          | full two-line caption under every tile                                                                                                                 | 2–4 d after spike; REST support **unverified**; start-only                                     |
| D. Full-screen WebFrame that reproduces our fixed layout maths                      | full typography                                                                                                                                        | 2–3 d; no tile geometry, transparency unverified, misaligns silently if Daily's layout changes |

- **Ruled (R4c, 2026-11-19): MVP = option A.** One line `"{name} - {note}"` (e.g. "Alex T - Founder of QnAStage.tv") composed by the backend at token issue and sent as Daily `user_name`; `layoutOf` adds `videoSettings.showParticipantLabels: true` + one `labels.*` style on every start and update (Daily resets omitted params). The privacy decision (names visible to all call participants and Daily webhooks) rests on R4c. Built by the stream-picture session. Two-line bold+note = Future via C (F-S3) or D (F-S4); B (banner) stays an optional featured-speaker complement.
- **Enforcement (R4d, R4e: room-level block, confirmed):** room admission (`SneatRoomAdmissionSource` → backend entry-token issue, meetingus `IssueEntryToken`/`entryTokenProps`) refuses a token while `caption.state = rejected-by-user`. The client gets "agree your caption first", with both lines and Accept actions. Once agreed, the agreed line is written into the token `user_name`, so joining never needs a rename. **Mid-call edit (R4e default, founder may override):** nobody is kicked; the current agreed line stays on air; the new moderator or user line is held as `pending` until the other side accepts. On agreement the backend bumps the stamp and that participant's client calls `setUserName(line, {thisMeetingOnly:true})`. This is not server-authoritative: a client that never applies it keeps the old name until rejoin, and the next token always carries the agreed line. Compositor latency is measured in F-S1. The on-stage-only block was the rejected alternative.
- Show page renders the same caption as HTML for on-air people (trivial).
- Wherever it renders, `layoutOf` must keep sending the full param set on each update.
- The show page renders the same caption as HTML next to the on-air question (trivial).
- Spikes F-S1–F-S4 are listed in the plan.

## 10. Single show, recurring, series

The domain today has **one-off shows only** (R3.1a, MVP). Each is a Calendarius happening with the same ID and its own code. There are no series or episode records. Recurrence (R3.1b) and series landings (B014) are P3 and should reuse Calendarius recurrence, not a new hierarchy. Discovery, profiles and series all wait for P3 and need the cross-Space listing storage approval.

## 11. Channel short link `/youtube/@{handle}` (R6/R6b; MVP by R6c; storage AP-6b + AP-6d)

Verified against sneat-co/videostreaming `origin/main e8a675f` and qnastage `a5def01`:

- **Handle is stored:** `ChannelDbo.Handle` (`backend/dbo4videostreaming/channel.go:50`, ≤100 bytes, `@`-prefixed, YouTube's casing). The record is global and keyed by the immutable ID: `ext/videostreaming/platforms/youtube/channels/{UC…}` (`dal4videostreaming/keys.go`). It also holds `SpaceIDs` (array-contains index) of the Spaces linked to the channel.
- **Refresh:** `refreshSnippet()` (`facade4videostreaming/channels.go:89`) copies title and handle from YouTube on a first claim (line 181, unverified channels only) and on `VerifyChannel` (line 391). There is **no periodic refresh**, so a handle renamed on YouTube stays stale until the next verify. Per R6, the old handle then 404s (no legacy redirects). The new one only resolves after a refresh; offer "refresh channel" in Studio, or refresh at each go-live (the go-live path already reads the channel, `golive.go:205`).
- **No lookup by handle exists.** Options (storage change, **founder approval**):
  - (a) a `handleLower` field on the channel record plus an equality query `handleLower == x AND verification.status == verified`. Single-field indexes are automatic; equality-only queries merge them. It is cheap but **not unique**: if a handle moves between two channels, both may match until refresh. Resolve by the newest `verification.verifiedAt` and refresh the loser.
  - (b) a `ext/videostreaming/platforms/youtube/handles/{handleLower}` doc → `{channelID}`, written in the same transaction as `refreshSnippet`. It is unique and a point read, but needs cleanup when the handle changes.
  - **Recommend (b)**: one read per hit and deterministic for a printed QR. **Approved (AP-6b).** It is written only where `refreshSnippet` runs today (first claim, verify). AP-6a (refresh at go-live) was declined, so a renamed handle resolves only after the next verify.
- **Shows for a channel without a cross-Space scan:** the show stores `channel{platform, channelID, handle}` (`dbo4qnastage/records.go:118–123`). **But `channelID` is set only "once a host goes live with a linked videostreaming channel"** (`stream_channels.go:358`), so upcoming shows don't carry it. Bounded query: channel → `SpaceIDs` (few) → per Space `spaces/{s}/ext/qnastage/shows where channel.channelID == X and settings.visibility == "public" and state in [scheduled, live]` (+ recent ended). That needs:
  1. `channel.channelID` set when the show is scheduled or published with a channel (storage change);
  2. a real `public` visibility value, since only `unlisted` exists today (`records.go:28`) and R6 never lists unlisted or private;
  3. a composite index per Space-scoped `shows` collection.
  - The alternative (a collection-group query over all `shows`) is a cross-Space scan and is not recommended (`rule:sneat-is-space-bounded`). The heavier alternative (a per-channel `upcoming` mirror on the channel record) overlaps the P3 discovery listing record, so decide both together.
- **Dispatcher placement (R6b):**
  - **Recommended: Angular router.** A `canMatch`/`canActivate` guard on a matcher for `['youtube', '@…']` calls one sneat-go endpoint (e.g. `qnastage/channel_dispatch?platform=youtube&handle=…` → `{code}` or `profile`) and returns a `UrlTree` to `/show/{code}` or `/youtube/@{handle}/profile`, with `replaceUrl`. Why: it reuses the API, auth-less read and visibility rules, keeps one routing source, and the edge only needs the static pattern `^/youtube/@[^/]+(?:/profile)?$` added to `deploy/qnastage-app/worker.mjs` to forward the path to the app.
  - **Edge worker (alternative):** a 302 before the SPA loads is faster for QR scans, but it puts a backend/Firestore call and visibility logic in the Worker. Today the Worker is a static route list ("the one list of the app's document routes"), so this is a second implementation of the same rule. Revisit only if SPA-load latency on scans proves a problem.
- **Outcome (founder dialog, 2026-11-19): 6b and 6d approved, 6a and 6c declined.** The 6c fallback applies:
  - The show's `channel.channelID` stays set only at go-live, so upcoming and ended shows can't be found by channel. The profile has **no upcoming or recent list**.
  - The dispatcher finds a live show through the go-live channel: handle doc → channel `spaceIDs` → per Space `shows where channel.channelID == X and settings.visibility == "public" and state == "live"`, `limit 2`. One hit → `/show/{code}`; zero or two → `/youtube/@{handle}/profile`, which shows the channel header plus the live shows from the same query (R6b "several live"), else "No live show right now".
  - **Composite index: dropped.** The 6c/6d query needed `state in [scheduled, live]` plus recent `ended`, ordered, which wanted the composite index. Without 6c only three equality filters are left, and no order and no range. Firestore serves equality-only queries by merging the automatic single-field indexes (`channel.channelID` inside a map is indexed automatically unless exempted), so 6d alone needs no composite index. If Firestore ever rejects the query (for example after a single-field index exemption), its error names the composite index to add.
- **Overlap with discovery (P3):** the profile is a per-creator slice of `/shows`. Build both on the same `public` visibility so `/shows/live` and `/shows/upcoming` later reuse the profile's card list; an upcoming list needs 6c or a listing record (post-MVP).

## 12. Public question pages for SEO (R7; MVP by AP-7 "MVP slice (Recommended)"; AP-6d approved)

**(1) URL.** Question IDs are `"q_" + 18 base62` (`facade4qnastage/ids.go:103–112`): mixed case, with an underscore. The router must **not lowercase them**, (no route lowercases path segments today; only `question-form.ts:74` lowercases a pasted link — keep it that way for `/q/` with a test).

- **Recommend `/show/{code}/q/{questionId}`.** It sits under the ID-prefix rule (R1), is short in shared links, and `q` is a static third segment. `edit` (`/show/{code}/edit` on #115) can't collide: it is a different static word and moves to `/studio` anyway (AP-1). `/show/{code}/question/{id}` reads better but adds length without SEO gain.
- **Optional slug** `/show/{code}/q/{questionId}/{slug}`. The slug is ignored for matching, and the page always emits `<link rel="canonical">` with the current slug. A stale or wrong slug renders the same page with the right canonical, and **never redirects**, so R2b holds and edited text never breaks links.
- **Edge:** add `^/show/${code}/q/q_[0-9A-Za-z]{18}(?:/[a-z0-9-]{1,80})?$` to `worker.mjs`.

**(2) Clip bounds.** What exists today:

- per question, `presentedAt` and `finishedAt` (`records.go:427–428`) and `liveTake.at`;
- the show's monotone `controls.airedAt`;
- per stream, `stream.intervals[{start, stop, confirmedAt}]`, so the stream start is recorded on our server clock.

Missing:

- **The YouTube VOD video ID is not stored anywhere.** Keys are write-only and there is no OAuth (option 3 is post-MVP). Two ways to get it:
  - MVP-cheap: the host pastes the VOD URL in Studio after the show.
  - Automatic: a public Data API `search.list` (`channelId`, `eventType=completed`, `type=video`; 100 quota units) with the existing `VIDEOSTREAMING_YOUTUBE_API_KEY`. Matching the right VOD is heuristic.
- Restarts create several intervals, and possibly several VODs, so each VOD must map to its interval.

The embed is `https://www.youtube.com/embed/{videoID}?start={s}&end={e}`:

- `s = floor(presentedAt − interval.start) − pad`, with pad about 5 s;
- `e = ceil(next.presentedAt − interval.start)`, where next is the next question presented in the same interval; failing that, `finishedAt + pad`, or the interval stop.

Error sources:

- YouTube's VOD starts when ingest begins, a few seconds after our `interval.start`;
- encoder startup;
- server clock skew.

Spike **S8**: measure the offset on a rehearsal VOD and calibrate the pad. If the founder approves, the measured offset is stored per VOD.

**Storage (approved, WS-1):** the clip reads the YouTube entry of `stream.watch[]` on `spaces/{spaceID}/ext/qnastage/shows/{showID}`, the same field the player uses (§3). The separate VOD field first proposed for AP-7 was dropped when the MVP session approved the merged shape. Example:

```json
{ "stream": { "intervals": [{ "start": "2026-11-21T17:00:03Z", "stop": "2026-11-21T18:02:10Z", "confirmedAt": "2026-11-21T17:00:06Z" }], "watch": [{ "platform": "youtube", "videoID": "dQw4w9WgXcQ", "interval": 0, "offsetSec": 4, "source": "host" }] } }
```

Clip bounds are computed from the existing question timestamps; no new field on questions.

**(3) SEO, honestly.**

- Today `worker.mjs` serves the SPA `index.html` for document routes (rewrite to `/index.html`) and injects **nothing**. `show-meta.ts` sets title, description and canonical in the browser only ("link-preview bots that do not run it see the defaults").
- Google renders JS with a delay. Other crawlers and link previews see the defaults.
- The sitemap is a static `websites/qnastage.tv/public/sitemap.xml` with landing pages only. `robots.txt` allows everything.
- **Recommend edge-rendered head in the app Worker:** for `/show/{code}` and `/show/{code}/q/{id}`, fetch one public read endpoint and use `HTMLRewriter` to inject:
  - `<title>`, the description and canonical (or `noindex`), and OG tags;
  - the question text in a `<noscript>`/pre-rendered block;
  - JSON-LD.

  The SPA still boots on top. Astro or static generation doesn't fit: the content is live and per show, and the landing build (`build.mjs`) is static.

- **JSON-LD:** `VideoObject` (`embedUrl`, `uploadDate`, `hasPart: Clip{startOffset, endOffset}`) is valid markup. But for an embedded YouTube video, Google usually attributes key moments to YouTube's own page, so rich results on ours are not assured. `QAPage` targets user-answered forums; a host's video answer probably does not qualify. The real gain is a unique, indexable text page per question with internal links from the show page.
- **Sitemap:** a global list of public questions needs a cross-Space listing, the same storage question as P3 discovery. MVP: no dynamic sitemap; crawlers find pages via links from the show page (the channel profile has no show list, 6c declined). Later, a Worker-served `sitemap-shows.xml` linked from a sitemap index.

**(4) Visibility and privacy.**

- **Unlisted and private shows:** no question pages (404), and their show page gets `noindex`. Today only planning gets noindex (X9; fix now).
- **Never public:** pending, rejected, hidden and withdrawn questions, and text removed at the author's request (`RemovedText`). An author removal after a page exists turns it into a 404 (`410` at the edge) and drops it from links.
- **Approved but never aired:** recommend **no page** in the MVP. There is no clip, and thin pages hurt SEO. Later, at most a `noindex` page.
- **Asker name:** shown publicly today on the anonymous board as "#n · {displayName}" (`audience-page.component.html:931`, contract `list.json`). On permanent indexable pages, recommend **omitting it by default**, with an asker opt-in at submit as a later consent item (U9).

**(5) Scope (approved by AP-7).** Its parts:

- **AP-7 MVP slice** (AP-6d approved):
  - the `/show/{code}/q/{id}` page for aired questions of public shows;
  - edge-injected meta;
  - the X9 noindex fix (done, qnastage#125);
  - the clip player only when `stream.watch[]` holds a YouTube video ID, otherwise text plus "Watch the show on YouTube".
- **Post-MVP:**
  - automatic VOD lookup;
  - the dynamic sitemap;
  - asker-name opt-in;
  - JSON-LD tuning;
  - discussions.
