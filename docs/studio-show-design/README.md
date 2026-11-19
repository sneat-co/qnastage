# AskStage Studio, public show page and channel link: approval packet (2026-11-19)

**Status: waiting for founder approval. Nothing here is production work.** The only code is the dev-only
mock route `/dev/show-design`. Only a development build contains it, and it answers only on localhost. It runs
on fixtures and starts no real stream, charge, invitation or write.

| File                                           | What it holds                                                                                                                                            |
| ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [decision-register.md](decision-register.md)   | Every decision, sorted as Confirmed (founder quote), Inherited (record ID), Proposed or Unresolved, plus the status table (single source)                |
| [feature-matrix.md](feature-matrix.md)         | MVP/post-MVP matrix for every feature in the brief, with evidence and the scope classes                                                                  |
| [architecture.md](architecture.md)             | Current-state map, routes and collision check, state separation, playback adapter, audio isolation, stream delay, captions, channel link, question pages |
| [phased-plan.md](phased-plan.md)               | Phase A (MVP, approved), B (low-cost, needs a yes), C (post-MVP), exploratory; spikes S1–S8, F-S1–F-S4; **approvals AP-1…AP-7**                          |
| [independent-review.md](independent-review.md) | Opus review of the mocks and this packet. No blockers; 3 majors (2 fixed in the mocks, 1 fixed in this packet)                                           |

## MVP launch scope (approved)

- **Audience page `/show/{code}`** (askstage#115 merged): questions, votes, boosts (L33), video questions,
  call-in. The private follow-up room moves into this page (R1; next task A2). Simulcast stays the only way to
  watch (L07), so the page **has no embedded player**.
- **Studio**: `/studio` (My shows), `/studio/show/new`, `/studio/show/{code}` (R2). This is a route move of
  today's host dashboard with **no redirects** (R2b). `/show` and `/show/` redirect to `/shows/`, a convenience
  redirect (R2c/R2d).
- **Stream picture** (askstage#121): landscape plus portrait with a footer band, background presets plus
  per-channel library, saved keys in the videostreaming channel, up to 2 destinations (L38). Twitch works as a
  pasted RTMP URL (B083).
- **One-line tile caption** "Alex T - Founder of AskStage.tv" (R4c), default = display title (R4b), with the
  user/moderator agreement rule (R4d). Until the two agree, the guest cannot join the room (R4e).
- **Channel link** `askstage.tv/youtube/@handle` (R6c). It dispatches to `/show/{code}` when exactly one show is
  live, and otherwise to `/youtube/@handle/profile` (R6b). The storage it needs is AP-6.
- **MVP gap found:** guest invite-link join (R7.1a/R7.4a/R6.7). The MVP session builds it in its own lane (A6).

## Not MVP (post-MVP by default; nothing here was approved)

Public discovery `/shows`, `/shows/live`, `/shows/upcoming` (P3); profiles and series (P3); embedded
YouTube/Twitch player with `?stream=` (P5); polls (P5); QR in the broadcast; "Next question" transitions (need
a hosted WebFrame, because a baseline layout change is a hard cut); two-line captions; OBS overlay; AI
participant; chat unification. Clickable polls exist only on AskStage's own page, never inside YouTube or Twitch
video.

## Approvals requested

The full text and example documents are in [phased-plan.md](phased-plan.md#approvals-requested).

1. **AP-1**: edit moves to `/studio/show/{code}/edit`, and `/host` folds into `/studio`.
2. **AP-2**: `/shows/` becomes a "Find a show" code-entry page in MVP (until discovery, P3).
3. **AP-3**: yes or no for each low-cost addition: B1 "Watch on YouTube/Twitch" link-out, B2 share link, B3
   destination status line, B4 speaker lower third.
4. **AP-4**: confirm that F025 means embedding AskStage in other sites (so the embedded player stays P5 via
   L07/R6.12).
5. **AP-5**: for information. A mid-call caption edit never kicks anyone, and it applies when both sides agree.
6. **AP-6a–d**: channel-link storage. 6a: refresh the handle at go-live. 6b: the `handles/{handleLower}` lookup
   doc. 6c: the show records its channel at schedule. 6d: opt-in `public` visibility. If 6c or 6d is declined,
   the profile ships without a show list.
7. **AP-7**: public question pages `/show/{code}/q/{questionId}` for aired questions of public shows (SEO,
   edge-injected meta, asker name omitted, host-pasted VOD clip; new field `stream.vods[]`). This needs AP-6d.

## Facts that changed the plan (verified 2026-11-19)

- One Daily live-stream instance accepts several RTMP URLs. Landscape to YouTube plus Twitch, and portrait to
  Shorts, therefore fit in 2 instances. A live run with 2 URLs is still pending (spike S2).
- Backstage audio is not broadcast, because start and update always send `participants.audio`. The remaining
  risk is speaker bleed, so guests should use headphones (S5).
- Daily baseline labels are one line from the token `user_name`. Meetingus sends no name today, so putting
  names in tokens is a privacy decision, which R4c rests on.
- The YouTube VOD ID is not stored anywhere. Shows have no `public` visibility today.
- Defect found and fixed: unlisted show pages were indexable (askstage#125, merged).

## Preview the mocks

```bash
pnpm install && pnpm nx serve askstage-app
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

Remove the mocks by deleting `apps/askstage-app/src/app/dev/show-design/` and its one route entry in `app.routes.ts`.
