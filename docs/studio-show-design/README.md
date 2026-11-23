# AMAStage Studio, public show page and channel link: approval packet (2026-11-19)

**Status: APPROVED 2026-11-19 (founder dialog).** No founder question is open for this scope; unrelated open items U5–U7 stay in the register. The only code is the dev-only
mock route `/dev/show-design`. Only a development build contains it, and it answers only on localhost. It runs
on fixtures and starts no real stream, charge, invitation or write.

| File                                           | What it holds                                                                                                                                            |
| ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [decision-register.md](decision-register.md)   | Every decision, sorted as Confirmed (founder quote), Inherited (record ID), Proposed or Unresolved, plus the status table (single source)                |
| [feature-matrix.md](feature-matrix.md)         | MVP/post-MVP matrix for every feature in the brief, with evidence and the scope classes                                                                  |
| [architecture.md](architecture.md)             | Current-state map, routes and collision check, state separation, playback adapter, audio isolation, stream delay, captions, channel link, question pages |
| [phased-plan.md](phased-plan.md)               | Phase A (MVP, approved, with lane owners), C (post-MVP), exploratory; spikes S1–S8, F-S1–F-S4; **approval results AP-1…AP-7**                            |
| [independent-review.md](independent-review.md) | Opus review of the mocks and this packet. No blockers; 3 majors (2 fixed in the mocks, 1 fixed in this packet)                                           |

## MVP launch scope (approved)

- **Audience page `/show/{code}`** (amastage#115 merged): questions, votes, boosts (L33), video questions,
  call-in. The private follow-up room moves into this page (R1; task A2).
- **Embedded YouTube/Twitch player on `/show/{code}`** (AP-4). The founder reads F025 as this player, so it is
  MVP. This ruling supersedes L07 ("simulcast only") and R6.12 (own player P5) for watching. Task A12: the host
  pastes the YouTube watch URL and types the Twitch channel into the new field `stream.watch[]` ("Approve, host
  pastes (Recommended)"), `?stream=` picks the provider, autoplay is muted. "Player first, link kept": the player sits on
  top, and the B1 link-out stays below it for chat and full screen, and as the fallback when the embed fails.
  Spike S6 runs first. Estimate M–L, 3–5 days.
- **Studio**: `/studio` (My shows), `/studio/show/new`, `/studio/show/{code}`, `/studio/show/{code}/edit` (R2,
  AP-1). This is a route move of today's host dashboard with **no redirects** (R2b), and `/host` folds into
  `/studio`. The canonical URL is `/shows/` ("Rule: canonical is /shows/"): `/shows`, `/show` and `/show/` all
  redirect (308) to `/shows/`, which is a "Find a show" code-entry page (AP-2). The MVP session builds the
  redirect in its own amastage PR.
- **Low-cost additions B1–B4** (AP-3), now Phase A tasks A13–A16: the "Watch on YouTube/Twitch" link-out, the
  share link, the Studio destination status line and the featured-speaker lower third.
- **Stream picture** (amastage#121): landscape plus portrait with a footer band, background presets plus a
  per-channel library, saved keys in the videostreaming channel, up to 2 destinations (L38). Twitch works as a
  pasted RTMP URL (B083).
- **One-line tile caption** "Alex T - Founder of AMAStage.tv" (R4c), default = display title (R4b), with the
  user/moderator agreement rule (R4d). Until the two agree, the guest cannot join the room (R4e). The mid-call
  rule stays the default (AP-5).
- **Channel link** `amastage.tv/youtube/@handle` (R6c). It dispatches to `/show/{code}` when exactly one public
  show is live, and otherwise to `/youtube/@handle/profile` (R6b). Storage: the `handles/{handleLower}` doc
  (AP-6b) and opt-in `public` visibility (AP-6d). 6a and 6c were declined, so the profile has no show list,
  the dispatcher finds a live show through the go-live channel, and no composite index is needed.
- **Public question pages** `/show/{code}/q/{questionId}` (R7, AP-7) for aired questions of public shows, with
  the clip from the host-pasted YouTube video ID in `stream.watch[]`.
- **Guest invite-link join** (R7.1a/R7.4a/R6.7). The MVP session builds it in its own lane (A6), then on-stage
  control (M2) and the viewer `canReceive` fix (M1, founder: "Fix in MVP").

## Not MVP (post-MVP by default; nothing here was approved)

Public discovery `/shows`, `/shows/live`, `/shows/upcoming` (P3); profiles with a show list, and series (P3);
automatic live/VOD video lookup through the YouTube Data API or OAuth ("Connect YouTube"); polls (P5); QR in the broadcast; "Next
question" transitions (need a hosted WebFrame, because a baseline layout change is a hard cut); two-line
captions; OBS overlay; AI participant; chat unification. Clickable polls exist only on AMAStage's own page,
never inside YouTube or Twitch video.

## Approval results (founder dialog, 2026-11-19)

The full text and example documents are in [phased-plan.md](phased-plan.md#approval-results-founder-dialog-2026-11-19).

1. **AP-1** "Approve both (Recommended)", with AP-2: edit moves to `/studio/show/{code}/edit`, and `/host` folds into `/studio`.
2. **AP-2** approved (same answer): `/shows/` becomes a "Find a show" code-entry page in MVP (until discovery, P3). Then
   "Rule: canonical is /shows/": `/shows`, `/show` and `/show/` redirect (308) to `/shows/`.
3. **AP-3** all four ticked: B1 link-out, B2 share link, B3 destination status line, B4 speaker lower third.
4. **AP-4** "No, F025 = player on show page": the embedded player is MVP (A12). It conflicts with L07 and R6.12;
   this ruling supersedes them for watching (X10).
5. **AP-5** no override given: the default mid-call caption rule stands.
6. **AP-6**: only "6b handles/{handleLower} doc" ticked, then "Add 6d, keep AP-7 MVP (Recommended)": 6b (`handles/{handleLower}` doc) and 6d (opt-in `public`) approved; 6a (refresh at go-live) and 6c
   (channel at schedule) declined.
7. **AP-7** "MVP slice (Recommended)": question pages, public shows only. The clip reads `stream.watch[]`
   (the separate VOD field first proposed for it is dropped, see item 9).
8. **Player vs link-out (U10)** "Player first, link kept (Recommended)": the player is on top, and the link-out stays below for
   chat and full screen, and as the fallback.
9. **Watch storage** "Approve, host pastes (Recommended)": one new field `stream.watch[]` on the show (YouTube
   watch URL pasted, Twitch channel typed). It feeds the player, B1 and the AP-7 clips, because a YouTube live
   video keeps its video ID as the replay. The MVP session approved the merged shape, so there is no
   separate VOD field. Shape and `Validate()` rules: [phased-plan.md](phased-plan.md#streamwatch-shape-approved).

## Facts that changed the plan (verified 2026-11-19)

- One Daily live-stream instance accepts several RTMP URLs. Landscape to YouTube plus Twitch, and portrait to
  Shorts, therefore fit in 2 instances. A live run with 2 URLs is still pending (spike S2).
- Backstage audio is not broadcast, because start and update always send `participants.audio`. The remaining
  risk is speaker bleed, so guests should use headphones (S5).
- Daily baseline labels are one line from the token `user_name`. Meetingus sends no name today, so putting
  names in tokens is a privacy decision, which R4c rests on.
- The YouTube VOD ID is not stored anywhere, and shows have no `public` visibility today. The approved
  `stream.watch[]` adds the video ID, and AP-6d adds `public`.
- Defect found and fixed: unlisted show pages were indexable (amastage#125, merged).

## Preview the mocks

```bash
pnpm install && pnpm nx serve amastage-app
```

Then open `http://localhost:4341/dev/show-design`. Surfaces: Public show (Current = the real audience page ·
MVP · Future · Question page), Discovery, Studio (Current = the real host dashboard · MVP · Future · Guest),
Channel link. The toolbar picks side by side or single, desktop 1280 or mobile 390, and the lifecycle state
(scheduled / preparing / live / ended). The query string reproduces a view, e.g.
`/dev/show-design?surface=studio&state=preparing&mode=single&variant=mvp&viewport=mobile` or
`/dev/show-design/frame/public-future?state=live&streams=both&stream=twitch`.

Interactions to try:

- On the Future show page, switch YouTube/Twitch. `?stream=` changes without a reload, and the poll vote and
  the question draft survive.
- Vote in the poll.
- In Studio, take a question on air.
- Move a person between backstage and the stage.
- Pick a background.
- Edit a caption and walk through the moderator agree/reject flow.
- As a guest, reject the moderator's line: Join stays disabled until both agree.
- Use the channel dispatcher (one live show vs the profile).

Every proposal block carries a scope tag (`MVP · built`, `MVP · missing`, `Post-MVP P5`, `Exploratory` …).

Remove the mocks by deleting `apps/amastage-app/src/app/dev/show-design/` and its one route entry in `app.routes.ts`.
