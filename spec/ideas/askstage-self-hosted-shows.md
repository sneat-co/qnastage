---
format: https://specscore.md/idea-specification
status: Draft
---

# Idea: AskStage self-hosted shows (OBS / Meld / VDO.Ninja)

**Status:** Draft
**Date:** 2026-11-16
**Owner:** alex
**Promotes To:** —
**Supersedes:** —
**Related Ideas:** —

## Problem Statement

Server-hosted shows on Daily.co cost roughly $2.10–$3.30+ per hour in call and RTMP fees, which squeezes the €9 per-show price and blocks flat monthly plans. How might we let creators who already stream with OBS or Meld run AskStage live Q&A shows without paying per-minute server video costs?

## Context

Cross-repository relations (backstage Ideas): Extends [askstage-tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md). The root product Idea stays in backstage with the other Sneat product Ideas.

In [AskStage.tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md), the approved MVP runs shows through Daily.co servers so any creator can go live from a browser without installing streaming software. That mode creates a direct variable cost per participant-minute and per RTMP minute, plus an uncapped bill risk if a room is left open.

Web research in the [host-hosted video mode research report](https://github.com/sneat-co/backstage/blob/main/spec/research/askstage-host-hosted-video-2026-11.md) examined how Live Lobby ($19/month Solo; $49/month Studio) and VDO.Ninja shift media onto peer-to-peer WebRTC and the host's own OBS Studio or Meld Studio setup. This Idea captures that optional mode as a future extension of `askstage-tv`.

## Recommended Direction

In this mode, show video travels directly between the host's computer and the guests (peer to peer), and the host's own streaming program composes the picture and sends it to YouTube or Twitch. Because our servers carry no media stream, the product pays almost nothing per show and can be sold for a flat monthly price.

### Tech stack — each component in brief

| Component | What it is | What it does in this flow | Who runs it |
|---|---|---|---|
| WebRTC peer-to-peer media | Browser-to-browser audio and video with no media server | Carries live camera and mic directly between the host and each caller in a star layout (guests connect only to the host, not to each other) | Host's and callers' browsers |
| Signalling | Small control service that lets two browsers find each other and exchange connection details | Hands out room/guest tokens, passes handshake messages, sends mute/kick commands, and checks heartbeats | AskStage servers or VDO.Ninja's signalling server |
| STUN and TURN relay | STUN finds a browser's public IP address; TURN relays media when a direct path is blocked | Falls back when NAT/firewalls block UDP; forced relay also hides IP addresses ($0.05/GB egress on Cloudflare Realtime TURN after 1,000 GB free; ~$0.40/GB US/EU on Twilio, unconfirmed; self-hosted `coturn` is VPS traffic cost) | AskStage (own TURN service recommended) |
| VDO.Ninja | Open-source WebRTC tool that turns a guest's camera into a clean browser-source video link | Gives us a proven P2P handshake, camera/mic handling, and `&relay`/`&privacy` options; does NOT give us accounts, question voting, queues, moderation rules, or billing | Browsers (licence for commercial embedding must be checked) |
| OBS Studio | Free streaming program on the host's computer with scenes, sources, encoder, and RTMP output | Combines the stage browser source with the host's camera, mic, and layout, encodes video, and streams to YouTube or Twitch | Host's computer |
| Meld Studio | Simpler alternative to OBS Studio with browser sources and live streaming | Combines the stage browser source and host camera and streams out to YouTube or Twitch | Host's computer |
| Browser source (stage page) | Web page rendered inside OBS or Meld at 1920×1080 | Displays the on-air guest's video, the active question, and the lower third | Served by AskStage; rendered on host's computer |
| AskStage pages (existing and new) | Existing: show page (questions and votes), host board, queue/green room. New: stage page, guest join page, host control dock | Runs audience questions, voting, caller screening, and stage controls without touching show video | AskStage servers |
| YouTube / Twitch ingest | RTMP/RTMPS broadcast receivers | Accepts the finished show stream directly from the host's OBS or Meld, not from AskStage | YouTube / Twitch |

### Overall architecture

```mermaid
flowchart LR
    Viewers["Viewers (YouTube / Twitch + Show Page)"]
    AskStage["AskStage Servers (Pages, Questions, Queue, Signalling)"]
    TURN["AskStage TURN Relay (Forced / Fallback Media)"]
    Caller["Caller Browser (Join Page + Green Room)"]
    HostDock["Host Control Dock (Browser / OBS Dock)"]
    HostOBS["Host PC: OBS / Meld (1920x1080 Stage Browser Source + Encoder)"]
    Ingest["YouTube / Twitch RTMP Ingest"]

    Viewers -- "Questions & votes (HTTPS)" --> AskStage
    AskStage -- "Pages, queue state, signalling" --> HostDock
    AskStage -- "Pages, queue state, signalling" --> Caller
    AskStage -- "Stage page HTML/state, signalling" --> HostOBS
    Caller <-- "WebRTC audio/video (P2P or via TURN)" --> HostOBS
    Caller -. "Relayed WebRTC when forced/blocked" .-> TURN
    TURN -. "Relayed WebRTC" .-> HostOBS
    HostOBS -- "Encoded RTMP/RTMPS stream" --> Ingest
    Ingest -- "Live broadcast" --> Viewers
```

Data flow by hop:

1. **Audience to AskStage:** Viewers submit and vote on questions on the AskStage show page. AskStage carries HTTPS/database traffic and pays normal web hosting cost.
2. **Host setup:** The host opens the control dock and loads the 1920×1080 stage page inside OBS or Meld. AskStage serves the page; the host's computer renders it.
3. **Caller join:** A caller opens the join link or QR code in a normal browser, checks camera and mic, and enters the green room. AskStage carries page and queue state only.
4. **Signalling handshake:** AskStage (or VDO.Ninja) signalling passes small connection messages between the caller browser and the host's stage browser source. AskStage pays negligible signalling cost.
5. **Address discovery and relay:** Browsers use STUN to check network paths. By default (with forced relay for IP privacy) or when a firewall blocks UDP, media goes through AskStage's TURN relay; otherwise it goes direct ISP-to-ISP. Direct hops cost AskStage $0; relayed hops cost AskStage ~$0.05/GB on Cloudflare TURN (~$0.045/hour at 720p per relayed guest).
6. **Screening and on-air switch:** The host screens the caller in the green room via the control dock and puts one caller on air. The stage browser source renders the caller's video, the active question, and the lower third.
7. **Compositing and encoding:** OBS or Meld mixes the stage browser source with the host's camera and mic, then encodes the final video. The host's CPU/GPU carries and pays for this step.
8. **Broadcast out:** OBS or Meld sends RTMP/RTMPS directly to YouTube or Twitch. The host's home upload carries it; AskStage pays $0 for RTMP or viewer delivery.

**What our servers DO:** serve pages, store questions and votes, run the caller queue and green room state, handle signalling and kicks, and provide optional/default TURN relay.

**What our servers do NOT do:** receive show media (unless relaying via TURN), record the show, composite video, or send RTMP streams out.

### User experience

#### Creator walk-through

1. **One-time setup:** In AskStage, copy the stage URL and add it as a 1920×1080 browser source in OBS Studio or Meld Studio. Add the host control dock inside OBS or keep it open in a browser tab. Run the built-in network and device pre-check.
2. **Before a show:** Open the show in AskStage, check that the dock shows the stage browser source is connected, share the show link and caller join link/QR code, and start streaming in OBS/Meld.
3. **During the show:** Pick approved questions on the host board so they appear on the stage overlay. Preview waiting callers in the green room from the control dock. Click to put one caller on air, speak with them live, and click to take them off air or end the call.
4. **After the show:** Stop the stream in OBS/Meld and end the show in AskStage. Review questions, votes, and participant records in AskStage; any video recording lives on the host's own disk if they recorded in OBS/Meld.

#### Caller walk-through

1. **Tap the link or QR code:** Open the invite link in a standalone browser (such as Chrome or Safari, not an in-app browser).
2. **Allow camera and mic:** Type a display name, accept consent/age notice, and grant camera and microphone access.
3. **Wait in the green room:** See a self-preview and queue status while waiting for the host to screen them.
4. **Go on air:** The host puts them on stage; their camera and voice go into the host's OBS/Meld broadcast and they hear the host directly.
5. **Leave:** Tap Leave (or be removed by the host), closing the peer connection immediately.

#### What goes wrong and what the person sees

- **Caller on a blocked network (strict NAT, corporate firewall, or cellular carrier blocking UDP):** Direct P2P fails and traffic uses TURN relay (or uses relay from the start). The caller sees a short "Connecting via relay…" status; latency may be higher and video quality may drop.
- **Host's upload is too weak:** RTMP (~4–8 Mbps for 1080p) plus guest video (~1.5–2.5 Mbps per 720p guest) exceeds the line. The host sees dropped-frame or low-bandwidth warnings and can switch the caller to audio-only or use a one-click fallback to a Daily room.
- **OBS or Meld is not running (or the stage source is hidden):** The host control dock displays "Stage not connected" so the host sees the gap before putting any caller on air.
- **Guest's browser is unsupported (for example, an in-app browser inside Twitch, Instagram, or TikTok):** The join page blocks entry early and shows "Open this link in Safari or Chrome to share your camera" with a one-tap copy-link button.

### When this wins over the Daily.co approach, and when it loses

Numbers below are taken from the [host-hosted video mode research report](https://github.com/sneat-co/backstage/blob/main/spec/research/askstage-host-hosted-video-2026-11.md).

| Metric | Daily.co server room | Self-hosted P2P (OBS / Meld) |
|---|---|---|
| Cost per hour: 5 people (host, 1 on air, 3 backstage) + streaming | $2.10/h ($2.91 or $3.09/h with recording) | Roughly $0.02–$0.20/h (TURN + signalling) |
| Cost per hour: 10 people (host, 1 on air, 8 backstage) + streaming | $3.30/h ($4.11 or $4.29/h with recording) | Roughly $0.02–$0.20/h for TURN + signalling (limited by home upload) |
| Forgotten room cost (2 connected, RTMP on, no cap) | $33.12 / 24 h; $993.60 / 30 days (with RTMP stopped at 3 h: $14.22 on day 1, then $11.52/day, $348.30 / 30 days, if only one stream session runs; no confirmed account spend cap) | $0 RTMP cost; minor signalling/TURN only if media stays active |
| Guest limits | Room default 200 (AskStage MVP limits on-air to 1 caller; backstage scales on SFU) | 1–2 on air + a few backstage previews on a home line (4–5 on fibre + strong PC) |
| Upload needed per guest (720p) | Single browser stream to Daily SFU; Daily handles RTMP out | ~1.5–2.5 Mbps each way per 720p guest, plus ~4–8 Mbps host RTMP out at 1080p |
| Server-side recording | Available ($0.01349/min + $0.003/min storage) | Lost (no server copy; host records locally in OBS/Meld) |
| Server-side caller removal | Daily room enforces kick on media server | Weakened (host browser is media authority; requires signalling kick + TURN credential revocation) |
| Streaming without OBS / Meld | Supported directly from Daily RTMP | Lost (OBS or Meld is required) |
| Per-minute metering | Metered by Daily server presence | Lost (relies on client heartbeats that a host can tamper with; bill by started show only) |

**Choose self-hosted when…**

- The creator already streams with OBS Studio or Meld Studio.
- The show needs 1–2 guests on air at a time.
- The creator runs frequent or long shows where per-show pricing hurts.
- The creator wants full control of scenes, overlays, and picture layout.

**Choose the Daily room when…**

- The creator has no streaming program or wants a browser-only setup.
- The creator streams from a phone only.
- The show needs more than 2–3 guests or a larger active backstage.
- The show needs server-side recording or strong server-enforced caller removal.
- The host's home upload bandwidth is weak or unstable.

## Alternatives Considered

- **Daily.co's own P2P mode (`sfu_switchover`):** Rejected. Daily still connects participants to its signalling servers and likely bills per participant-minute, probably supports only about 2–3 people in P2P (not confirmed: Daily documents no number), and probably cannot run server RTMP or cloud recording in pure P2P (inferred: both need the media on Daily's servers).
- **Pure browser-based compositor without OBS/Meld:** Rejected for this mode. Mixing video in the cloud brings back the media-server cost this Idea exists to remove.
- **Self-hosted mode as the only AskStage video engine:** Rejected. Creators without OBS/Meld cannot use it, and home-network failures would block the core MVP.

## MVP Scope

**Recommendation (not a decision; prices are NOT decided):**

- **Sequencing:** Do NOT build or ship this mode before the Daily-based paid show in [AskStage.tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md) ships with its show-length limits and Daily spend controls in place.
- **Target offer:** Introduce later as a clearly labelled beta add-on on a flat monthly plan (for example around €19/month, matching Live Lobby Solo at $19/month — **prices are NOT decided**). Do not put it on the €9 per-show plan, where per-show pricing scales with audience size rather than media cost.
- **Beta limits:** 1 caller on air plus 1 backstage guest, 720p video, TURN relay forced by default for IP privacy, and OBS Studio or Meld Studio required. Offer a one-click fallback to a Daily room if the host's network fails.
- **Rough effort (research estimate):** about 4.5 person-weeks on top of VDO.Ninja (range 3–5) versus about 7.5 person-weeks (range 6–8) from scratch.
- **Biggest risks:** higher support load from home networks and OBS setups, weaker moderation and no server recording, IP leakage if relay is not forced, inability to serve non-OBS creators, and the separate Daily spend-cap gap that must be fixed first.

## Not Doing (and Why)

- Shipping before the Daily.co MVP and its show-length/spend caps — Daily runaway spend is an immediate risk regardless of this mode.
- Serving creators without OBS or Meld in this mode — browser-only shows stay on Daily.
- Multi-guest panels (3–10 callers on stage) over P2P — home upload and CPU fail; larger panels belong on Daily SFU servers.
- Server-side recording or per-minute billing in P2P mode — both require media on our servers.

## Key Assumptions to Validate

Graveyard stress test per [`docs/graveyard/README.md`](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/README.md):

- **Default behaviour:** Creators who already run OBS/Meld either use **VDO.Ninja** directly (free) or **Live Lobby** ($19/month), or simply read YouTube/Twitch chat without live callers.
- **Immediate user advantage (hypothesis, not fact):** AskStage combines audience question voting, caller green room, and the on-screen question overlay in one place—removing manual VDO.Ninja link juggling and chat copy-paste—under a flat monthly price instead of per-show fees.
- **Participation burden:** The host installs one browser source and dock once and runs the show controls; in return they get structured questions and callers without per-minute video bills. Callers open one link and wait in a green room; in return they get a clear path onto the stream.
- **Graveyard comparison:**
  - [`top7for.me`](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/top7for-me.md) failed because it did not beat the user's existing WhatsApp conversation and asked participants to work for future data. Here, if raw VDO.Ninja + Twitch chat is already "good enough", creators will not add AskStage.
  - [`MyTop7.team`](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/mytop7-team.md) warns that setup friction before immediate value kills adoption, and that a working MVP is not demand evidence. Adding OBS browser-source setup increases friction before first value.
- **Cheapest disproof experiment:** Before writing product code, build a hand-made 1920×1080 stage page paired with standard VDO.Ninja links and test it on real shows with **3 creators who already use OBS**.
- **Evidence threshold:** Build only if creators run the show smoothly with voluntary audience questions/callers, prefer it over their existing VDO.Ninja/chat flow, and at least 2 of 3 commit to using it again or paying the target flat monthly fee. Park or stop if they revert to raw VDO.Ninja/chat or setup/network trouble disrupts the show.

| Tier | Assumption | How to validate |
|---|---|---|
| Must-be-true | OBS/Meld creators prefer AskStage's question + queue + stage flow over raw VDO.Ninja/Live Lobby and will pay a flat monthly fee for it. | Hand-made stage page + VDO.Ninja links tested live with 3 OBS creators before engineering. |
| Should-be-true | Forced TURN relay gives acceptable audio/video latency and keeps relay cost under ~$0.20/show hour. | Measure latency, drop rate, and GB per show hour on Cloudflare Realtime TURN during test shows. |
| Might-be-true | Building on VDO.Ninja cuts engineering effort from ~7.5 to ~4.5 person-weeks without licensing or reliability blockers. | Verify VDO.Ninja licence terms and test Meld/OBS browser-source behaviour before committing to VDO.Ninja. |

## SpecScore Integration

- **New Features this would create:** TBD at spec time (only after the Daily-based MVP ships and the 3-creator disproof test passes).
- **Existing Features affected:** none yet; later touches AskStage show page, host board, green room, and billing plan definitions.
- **Dependencies:** [askstage-tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md), [host-hosted video mode research report](https://github.com/sneat-co/backstage/blob/main/spec/research/askstage-host-hosted-video-2026-11.md).

## Open Questions

- What are VDO.Ninja's exact licence terms for commercial embedding in a paid product? (Must be checked before choosing the VDO.Ninja path.)
- Does Meld Studio's browser source support everything the 1920×1080 stage page and host control dock need (WebRTC playback, codecs, audio routing, custom docks)?
- How should IP privacy work with forced TURN relay—is relay-by-default acceptable for latency and quality, and should hosts be allowed to toggle direct P2P?
- How would a per-show charge or abuse limit be metered without a server in the media path, given that client signalling heartbeats can be tampered with?
- Unresolved items from the [research report](https://github.com/sneat-co/backstage/blob/main/spec/research/askstage-host-hosted-video-2026-11.md): Daily's exact P2P billing and participant limit (ask Daily), Daily's account-level spend cap (ask Daily), and Live Lobby's show-length/resolution limits and no-OBS behaviour (read its FAQ directly).

---
*This document follows the https://specscore.md/idea-specification*
