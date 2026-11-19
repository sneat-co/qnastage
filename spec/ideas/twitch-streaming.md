---
format: https://specscore.md/idea-specification
status: Specifying
---

# Idea: Streaming AskStage shows to Twitch

**Status:** Specifying
**Date:** 2026-11-19
**Owner:** alex
**Promotes To:** twitch-streaming
**Supersedes:** —
**Related Ideas:** —

## Problem Statement

How might we let a Twitch creator run a paid AskStage video show that their viewers watch on Twitch, alone or simulcast with YouTube, without AskStage taking on a Twitch OAuth integration?

## Context

Twitch is the second platform in the GTM plan: "Twitch already has native viewer call-ins with a backstage, so lead with votes and video questions there, not call-ins" ([GTM plan](https://github.com/sneat-co/backstage/blob/main/docs/askstage/ASKSTAGE_GTM_PLAN.md), channel 7). The qualifying creators are on "YouTube or Twitch, of any size".

The approved scope already treats Twitch as a plain RTMP destination. Decision B083 says: "External RTMP simulcasting is INCLUDED: multiple destinations using stream URLs/keys (e.g. YouTube, Twitch, Facebook). No OAuth platform integration required." It also says that "failed destinations auto-retry without disrupting primary stream" ([DECISIONS.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/DECISIONS.md)).

What exists in this repo:

- The host's video panel accepts an `rtmp:`/`rtmps:` URL plus a stream key, and an optional second destination (`libs/extensions/askstage/runtime/src/lib/host/video-start-panel.component.ts`).
- `POST start_video_show` validates the targets and starts the stream. The keys are never stored or logged (`backend/api4askstage/video_start.go`, `backend/facade4askstage/video.go`).
- The show's channel platform is free text, so `twitch` can already be entered when planning a show.

What blocks Twitch, and YouTube too:

- `ShowStreamer` is "PROVISIONAL until the provider test". `StreamCoordinator` says "Do not mount". The Meetingus live-stream port is the draft [sneat-co/sneat-work#87](https://github.com/sneat-co/sneat-work/pull/87), "land as a port with no host wiring" ([parked work](https://github.com/sneat-co/backstage/blob/main/docs/parked-work.md)).
- The approved Daily RTMP provider test (L21) covers a private YouTube key only.
- Paid-show audience levels can be read automatically only for YouTube. `showpurchase/audience.go` accepts `source: "read"` only for `youtube`, and `purchase4askstage/show_evidence.go` requires `youtube`. For the pilot, Twitch creators are placed by hand from their follower count (L23, [PHASED_PLAN.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/PHASED_PLAN.md)).

## Recommended Direction

Keep Twitch an RTMP destination, as B083 decided, and close the gaps around it in four steps:

1. Land and wire the shared Daily streamer behind `ShowStreamer`, which every platform needs.
2. Extend the provider test with a Twitch run, so that Daily's encoder output and per-destination events are measured against Twitch's ingest guidance.
3. Add a **Twitch preset** to the host's video panel: it fills in the ingest URL, links to where the stream key lives, and names the destination in status messages.
4. Add a **Twitch audience reader**, so that Twitch creators can buy a paid show at the right level without a manual step.

This keeps AskStage free of Twitch OAuth for streaming: the creator pastes a key, as in OBS. The only Twitch API use is a read-only app token for the public follower total, which needs no creator consent. The work splits by owner: the streamer and the provider test sit in the shared Meetingus/Videoroomius layer, and the preset, wording and audience reader sit in this repo.

## Alternatives Considered

- **Twitch OAuth "connect your channel" with automatic stream key retrieval** (`channel:read:stream_key`). Smoother first run, but it adds a consent screen, token storage and refresh, and a privileged scope, against B083's "No OAuth platform integration required". Revisit only if pasting the key proves to be a real drop-off.
- **Point creators at the [OBS overlay](obs-overlay.md) and let them stream from their own OBS.** That covers creator-run streams with no callers. It does not deliver the paid video show with call-ins and backstage, which is the product being sold. The two are complementary.
- **A restreaming service (Restream, etc.) between Daily and Twitch.** One more vendor, cost and failure point. Daily already sends to several endpoints from one stream.

## MVP Scope

A host on the Twitch preset pastes a Twitch stream key, optionally adds YouTube as the second destination, and goes live. Viewers see the show on Twitch with the D7 mark within the ingest delay. The host sees per-destination status. A Twitch creator gets a paid-show audience level from their follower total. Timebox for the AskStage-side work: about 1–1.5 engineer-weeks after the shared streamer has landed. The streamer itself is the Meetingus port's own work and is not sized here.

## Not Doing (and Why)

- Twitch OAuth or automatic stream key fetching — B083 keeps destinations to URL + key.
- Reading or writing Twitch chat (`!q` bots, chat-to-question import) — needs a user token and chat scopes; a separate Idea if wanted.
- Twitch Stream Together (Guest Star) integration — call-ins are not the Twitch differentiator (GTM plan); AskStage's own call-in stays.
- More than two destinations per show — the current validated limit; raising it waits for the provider test's destination-limit and billing results.
- Twitch Enhanced Broadcasting or multi-rendition ingest — Daily sends one rendition; not needed for an AMA.

## Key Assumptions to Validate

Graveyard stress test per [`docs/graveyard/README.md`](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/README.md):

- **Default behaviour:** A Twitch creator streams from OBS and takes questions from chat, optionally with Stream Together for guests.
- **Immediate user advantage (hypothesis):** Viewers get upvoted and video questions on one page, and the creator streams the same show to Twitch and YouTube at once with no OBS setup.
- **Participation burden:** The creator pastes one stream key per show. Viewers open the AskStage link from the stream mark.
- **Graveyard comparison:** As with top7for.me, the risk is that Twitch's native tools plus chat are "good enough". That is why the GTM plan leads with votes and video questions on Twitch, not call-ins. A working Twitch stream is not demand evidence (MyTop7.team).
- **Cheapest disproof:** One founder-hosted or invited Twitch show, streamed through a Daily test room to a Twitch test channel within L21's spending limits. Count viewer submissions and votes versus chat questions.
- **Evidence threshold:** Build the preset and reader if at least one Twitch show gets a clear share of its questions through AskStage rather than chat. Keep Twitch as a "custom RTMP" destination only, with no specific work, if viewers stay in chat.

| Tier | Assumption | How to validate |
|------|------------|-----------------|
| Must-be-true | Daily's RTMP output is accepted by Twitch ingest and is stable for a two-hour show | Twitch run in the provider test: stream health, disconnects, keyframe interval as seen in Twitch Inspector |
| Must-be-true | Twitch's terms allow simulcasting the show to YouTube at the same time for the creators we target | Read Twitch's current simulcasting guidelines before the preset ships |
| Should-be-true | Twitch viewers move to the AskStage page to ask and vote | The disproof show above |
| Might-be-true | The public follower total is enough to place Twitch creators into the existing audience levels | Compare automatic placement with the manual L23 placement for the pilot creators |

## SpecScore Integration

- **New Features this would create:** [twitch-streaming](../features/twitch-streaming/README.md).
- **Existing Features affected:** [show-length-limit](../features/show-length-limit/README.md) (the stream bound applies to every destination).
- **Dependencies:** the Meetingus live-stream port and the Daily RTMP provider test (gate G13); the broadcast-consent wording (gate G6).

## Open Questions

None at this time; the open items are tracked in the feature.

---
*This document follows the https://specscore.md/idea-specification*
