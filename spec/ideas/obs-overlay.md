---
format: https://specscore.md/idea-specification
status: Draft
---

# Idea: OBS overlay for creator-run streams

**Status:** Draft
**Date:** 2026-11-19
**Owner:** alex
**Promotes To:** —
**Supersedes:** —
**Related Ideas:** —

## Problem Statement

How might we put QnAStage's questions on screen for a creator who already streams from OBS (or Meld, Streamlabs) to YouTube or Twitch, so that viewers see which question is being answered and where to ask, without the creator moving their show into a QnAStage room?

## Context

The GTM plan's first shows run on the creator's own stream: "Creators run a live AMA on their own YouTube or Twitch stream, and the audience keeps watching there" ([GTM plan](https://github.com/sneat-co/backstage/blob/main/docs/qnastage/QNASTAGE_GTM_PLAN.md)). Episodes 1–2 run on plain YouTube Live (decision D3). Today QnAStage reaches the stream only through a server-side Daily.co broadcast. Its RTMP streamer is not wired yet (`ShowStreamer` is provisional, and the Meetingus port is the draft [sneat-co/sneat-work#87](https://github.com/sneat-co/sneat-work/pull/87)). A creator who streams from OBS has no way to show the questions on screen, except for screen-capturing the audience page.

Prior art in this repo's competitor notes: Live Lobby ships an OBS overlay but "requires OBS/Meld browser source setup" (`marketing/competitors/live-lobby.md`). Chat question bots collect `!q` from chat and show it "via an OBS overlay" (`marketing/competitors/chat-question-bots.md`). VDO.Ninja is the power-user baseline (`marketing/competitors/vdo-ninja.md`).

The wider Idea [QnAStage self-hosted shows](https://github.com/sneat-co/backstage/blob/main/spec/ideas/qnastage-self-hosted-shows.md) (in `sneat-co/backstage`) moves callers' video into the host's OBS over peer-to-peer WebRTC (about 4.5 person-weeks, after the Daily MVP). This Idea is the much smaller first step: questions only, no media, no callers.

The data already exists in public form. `GET board/{code}/live` returns the show state, the current question and the vote counts. `GET board/{code}/list/{v}` returns the public question list. The CDN caches both for 5 seconds while the show is live (`backend/api4qnastage/handlers.go`, `liveSeconds`). The on-stream mark D7 (`🎙️ QnAStage.tv/{code}  @handle`) is already defined (`streamMark` in `backend/facade4qnastage/video.go`).

## Recommended Direction

Add one public, read-only page per show, `qnastage.tv/{code}/overlay`, built to be added to OBS as a 1920×1080 **Browser Source** with a transparent background. It shows three things, each placed in a fixed safe area so that it does not cover the creator's face cam:

1. The **question on air** (lower third): its text, plus the asker's public display name if the board already shows it.
2. **Where to ask**: the D7 mark, a QR code to `qnastage.tv/{code}`, and whether submissions are open, paused or closed.
3. Optionally, the **next three** questions by votes, toggled by a URL parameter.

The page only reads the two public endpoints and polls at the `pollSeconds` they return. It adds no write, no token, no stored record and no new Firestore path. OBS may keep the page open for hours, so the page treats a stale or failed read as "keep the last good frame" and never shows an error banner on stream. The host dashboard gets an **"Use in OBS"** card, the screen's entry point. The card shows the overlay URL with a copy button, the recommended Browser Source settings (1920×1080, "Shutdown source when not visible" off), and a preview link. The URL is public, but everything on it is already public on the show page, so it leaks nothing new.

This beats the alternatives on cost and speed. It is mostly a frontend page reusing existing reads, it works the same for YouTube and Twitch, and it gives the creator-run shows in the GTM plan something QnAStage-branded on screen before the Daily RTMP path exists.

## Alternatives Considered

- **Screen-capture the audience page in OBS.** Works today with no code, but it has an opaque background, a mobile layout and a sign-in prompt, and shows no lower third. Fine as the disproof experiment below, but not a product.
- **The full self-hosted stage page with callers' video (the backstage self-hosted Idea).** Larger (about 4.5 person-weeks), needs TURN, signalling and a moderation design, and is sequenced after the Daily MVP. The overlay does not block it; the stage page can reuse the overlay's layout later.
- **An OBS plugin or OBS WebSocket integration.** Needs a native install per OS and per OBS version. A Browser Source needs nothing installed and also works in Meld and Streamlabs.

## MVP Scope

One overlay layout (lower third + "ask here" corner with QR), for one show code, polling the existing public reads, plus the host dashboard's "Use in OBS" card. Timebox: about 3–5 engineer-days including tests. Done when a creator can add the URL to OBS, mark a question as current from the host board, and see it on their YouTube or Twitch stream within 10 seconds. A text show also needs a host-controlled "current question" and live state. That is the go-live sheet ([SHOW_GO_LIVE_SHEET.md](https://github.com/sneat-co/backstage/blob/main/docs/qnastage/SHOW_GO_LIVE_SHEET.md), Sheet 1d, proposal), a dependency and not part of this Idea.

## Not Doing (and Why)

- Callers' video or audio in OBS — that is the self-hosted stage page, a separate and larger Idea.
- Theme editor or custom CSS — one well-placed default layout first; creators can already crop or move the Browser Source in OBS.
- Chat ingestion (`!q` from Twitch/YouTube chat) — needs platform OAuth, which decision B083 deliberately avoids.
- A private or tokenized overlay URL — everything shown is already public on the show page.
- OBS WebSocket automation (switching scenes when a question goes live) — native integration cost; revisit only on demand.

## Key Assumptions to Validate

Graveyard stress test per [`docs/graveyard/README.md`](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/README.md):

- **Default behaviour (observed in competitor notes):** OBS creators read questions off chat, paste them into a text source by hand, use a chat-question bot overlay, or use nothing.
- **Immediate user advantage (hypothesis):** Viewers see on stream that a question was picked and where to ask the next one, which should raise submissions during the same show. The creator saves the copy-paste.
- **Participation burden:** The creator adds one Browser Source once and gets a branded lower third. Viewers do nothing new.
- **Graveyard comparison:** top7for.me failed because it did not beat the existing conversation. Here, the risk is that chat plus a free `!q` bot is "good enough". MyTop7.team warns that setup friction before first value kills adoption. A single Browser Source URL is the smallest setup an OBS creator knows, but it is still setup.
- **Cheapest disproof:** Before building the page, run the next founder test show (L20) with OBS capturing the audience page through a crop and a chroma filter, and compare questions per hour with episode 1.
- **Evidence threshold:** Build if the on-screen "ask here" prompt visibly raises submissions, or if at least 2 of 3 OBS creators asked say they would use it in their next show. Park if creators keep reading from chat and ignore the overlay.

| Tier | Assumption | How to validate |
|------|------------|-----------------|
| Must-be-true | Showing the current question and the ask link on stream raises viewer participation versus chat-only | Founder test show with a captured audience page; compare submissions per hour with episode 1 |
| Should-be-true | A 5–10 second update delay is acceptable to hosts | Time the delay in the test show from host action to on-stream change |
| Might-be-true | Creators keep the overlay in later shows without prompting | Count shows whose overlay URL is read while the show is live |

## SpecScore Integration

- **New Features this would create:** `obs-overlay` (public overlay page + host "Use in OBS" card).
- **Existing Features affected:** none; reuses the public board reads and the D7 mark.
- **Dependencies:** a live state and current question for text shows (go-live sheet, Sheet 1d) or for video shows; the `twitch-streaming` Idea is independent.

## Open Questions

- Should the overlay show the asker's display name, or only the question text? It depends on what the public board already shows and on the broadcast-consent wording (gate G6).
- Does reading the overlay count as a page view in the analytics plan, or should it be excluded so that it does not inflate audience numbers?

---
*This document follows the https://specscore.md/idea-specification*
