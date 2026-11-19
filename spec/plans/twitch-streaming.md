---
format: https://specscore.md/plan-specification
status: Draft
---

# Plan: Streaming to Twitch

**Status:** Draft
**Source Feature:** twitch-streaming
**Date:** 2026-11-19
**Owner:** alex
**Supersedes:** —

## Summary

Make Twitch a first-class destination for AskStage video shows and give Twitch creators an automatic paid-show audience level. Most of the effort is the shared streamer that every platform waits on. The Twitch-specific work is small.

| Task | Owner repo | Rough effort |
|---|---|---|
| 1. Land the Meetingus live-stream port | sneat-co/sneat-work (Meetingus/Videoroomius) | 3–5 days, mostly review and the real-account probe |
| 2. Wire the streamer into the AskStage host | sneat-co/askstage | 3–5 days |
| 3. Twitch run in the provider test | sneat-co/askstage (scripts) + owner's Twitch test key | 1 day + the owner's time |
| 4. Destination presets in the video panel | sneat-co/askstage | 1–2 days |
| 5. Per-destination status | sneat-co/askstage + Meetingus events | 2–3 days |
| 6. Consent wording for Twitch | sneat-co/askstage | 0.5 day after G6 |
| 7. Twitch audience reader | sneat-co/askstage | 2–3 days |

Total: about 3 engineer-weeks, of which about 1.5 weeks is shared streaming work (tasks 1, 2 and 5) that YouTube needs as well.

## Approach

### Sequence

Do tasks 1 → 2 → 3 in order: nothing reaches Twitch until the streamer is wired, and the Twitch-specific defaults (ingest URL, encoder limits) come from task 3. Tasks 4 and 7 can start at any time behind the existing validation, because the panel already sends `{url, key}`. Task 5 waits for task 3 to show what Daily's events report per destination. Task 6 waits for the G6 wording approval.

### Constraints carried from the decisions

- B083: destinations are URL + key only, with no OAuth for streaming.
- Keys are never stored, logged or echoed back in errors. The existing redaction tests in `backend/api4askstage/video_start_test.go` must keep passing.
- L21: provider tests run on the existing Daily account within its total spending cap, on `grouptest-*` rooms only, with no webhook or account-setting changes. The Twitch test key goes in the local configuration file only, never in output or commits.
- No new Firestore path without a sneat-co/sneat-datatug definition first (CI `firestore-collections`). The audience reader reuses the existing purchase-audience records.

## Tasks

### Task 1: Land the Meetingus live-stream port

**Id:** task-1
**Verifies:** twitch-streaming#ac:simulcast
**Depends-On:** —
**Status:** planning

Finish [sneat-co/sneat-work#87](https://github.com/sneat-co/sneat-work/pull/87) as a port with no host wiring, as its review asked. The port starts a Daily live stream with the `endpoints` form, so that a single destination can be retried, and stops it. Its errors are opaque and contain no target text. Verify with the port's own tests and the real-account probe in sneat-co/sneat-work#88.

### Task 2: Wire the streamer into the AskStage host

**Id:** task-2
**Verifies:** twitch-streaming#ac:simulcast, twitch-streaming#ac:status
**Depends-On:** 1
**Status:** planning

Bind the Meetingus port as `StreamDriver` in `backend/askstageext`. Mount `StreamCoordinator` and `StreamWorker` once their "do not mount" preconditions hold: single-owner lifetime, recovery discovery and event synchronization. Enable `simulcastCapability` for two destinations. Verify that `start_video_show` with two targets starts one stream, that duplicates are refused, and that the show-length bound stops it. This task is not Twitch-specific; it unblocks YouTube too.

### Task 3: Twitch run in the provider test

**Id:** task-3
**Verifies:** twitch-streaming#ac:ingest
**Depends-On:** 2
**Status:** planning

Extend the L21 RTMP provider test with one Twitch destination and one YouTube destination, on a Twitch test channel the owner controls. Record:

- the working ingest URL and RTMPS support;
- the keyframe interval and bitrate as Twitch Inspector shows them;
- the disconnects;
- what Daily's per-destination events report.

Check the result against Twitch's ingest guidance: 2-second keyframes, CBR, at most 6,000 kbps video, AAC audio. Those figures come from third-party sources and are not yet confirmed on Twitch's own page. Answer the feature's ingest and encoder open questions, and record the costs within the spending cap.

### Task 4: Destination presets in the video panel

**Id:** task-4
**Verifies:** twitch-streaming#ac:preset
**Depends-On:** —
**Status:** planning

In `libs/extensions/askstage/runtime/src/lib/host/video-start-panel.component.ts`, add a Twitch / YouTube / Custom RTMP choice for each destination, with a pre-filled editable URL and a key help line. A show whose channel platform is `twitch` defaults to the Twitch preset. Use the URL from task 3, or the expected global ingest behind a constant until then. Component specs cover the default, an edited URL, two presets and an unchanged request body. Read Twitch's simulcasting guidelines before release.

### Task 5: Per-destination status

**Id:** task-5
**Verifies:** twitch-streaming#ac:status
**Depends-On:** 3
**Status:** planning

Expose the state of each destination (starting, live, retrying, failed) from the stream events to the host dashboard, labelled by preset name. Retry a failed destination with the endpoint add/remove calls, without stopping the others (B083). Test by revoking the Twitch key mid-stream: YouTube stays live, and no credential text reaches the UI, the logs or the API errors.

### Task 6: Consent wording for Twitch

**Id:** task-6
**Verifies:** twitch-streaming#ac:consent
**Depends-On:** —
**Status:** planning

Once gate G6 approves the broadcast-consent wording, make the caller and host notices name each destination platform, and say that Twitch keeps its own recording and clips. Update the specs in `libs/extensions/askstage/runtime/src/lib/call-in/` for the caller notice.

### Task 7: Twitch audience reader

**Id:** task-7
**Verifies:** twitch-streaming#ac:audience
**Depends-On:** —
**Status:** planning

Add `backend/showpurchase/twitch_audience.go` next to `youtube_audience.go`:

- an app access token from client credentials;
- Get Users to turn the login into the numeric ID;
- Get Channel Followers for the `total`.

Allow `source: "read"` for `twitch` in `audience.go`, validate Twitch IDs as numeric in `channel_identity.go`, and accept Twitch in `purchase4askstage/show_evidence.go`. Fall back to the manual "confirmed" path on any failure. Test with a fake HTTP server covering success, a missing user, a rate limit and a timeout. The mapping of follower totals to levels is a pricing decision; keep the YouTube bands until it is made.

## Open Questions

The decisions remain in the [owning Feature](../features/twitch-streaming/README.md#open-questions).

---
*This document follows the https://specscore.md/plan-specification*
