---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Streaming to Twitch

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/twitch-streaming?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/twitch-streaming?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/twitch-streaming?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/twitch-streaming?op=request-change) |
**Status:** Draft
**Date:** 2026-11-19
**Owner:** alex
**Source Ideas:** twitch-streaming
**Supersedes:** —

## Summary

A host can stream an AskStage video show to Twitch by choosing the Twitch preset and pasting their Twitch stream key. Twitch can be the only destination or one of two, for example Twitch plus YouTube. A Twitch creator can buy a paid show at the audience level read from their public follower total. Twitch stays a plain RTMP destination (decision B083): AskStage stores no Twitch credential and needs no OAuth.

## Problem

Twitch is AskStage's second platform, but today a Twitch creator can only type an unlabelled RTMP URL and key into the video panel. The stream behind that panel is not wired up yet. The Daily RTMP path has been tested only against YouTube. Paid-show audience levels are read automatically only for YouTube channels.

## Behavior

### Destinations

The host's video panel (`video-start-panel.component.ts`) offers a destination choice for each target: **Twitch**, **YouTube** or **Custom RTMP**.

- **Twitch** pre-fills the ingest URL with the value the provider test confirms (expected `rtmps://live.twitch.tv/app`; see Open Questions). The URL stays editable for a regional ingest. A help line says where the key is: Twitch Creator Dashboard → Settings → Stream → Primary Stream key. The key field stays a password field.
- **Custom RTMP** keeps today's behaviour.
- The second destination keeps the existing rules: at most two, and no duplicate endpoint (scheme and host compared case-insensitively, path and key compared exactly).
- The choice changes only the pre-fill, the labels and the status wording. The request to `start_video_show` stays `{url, key}`, the key is still never stored or logged, and errors still carry no credential text.

### Stream to Twitch

On go-live, the shared show streamer (Meetingus `LiveStreamer` behind `ShowStreamer`) sends one Daily live stream to every destination, using Daily's `endpoints` form so that a single destination can be retried on its own. The stream must meet Twitch's ingest guidance, which the provider test confirms. The current third-party reading is: 2-second keyframe interval, CBR, at most 6,000 kbps video, AAC audio. The stream bound in [show-length-limit](../show-length-limit/README.md) applies to every destination.

### Per-destination status

The host dashboard shows each destination by name ("Twitch", "YouTube" or the custom host), with its state: starting, live, retrying or failed. When one destination fails, it retries without interrupting the others (B083). How "live" is measured per destination follows whatever Daily's events report in the provider test (D12 is still open).

### Consent wording

The broadcast-consent and caller notices name Twitch when it is a destination. They say that the platform keeps its own recording (a Twitch VOD) and clips, which AskStage cannot withdraw. This uses the gate G6 wording once that wording is approved.

### Twitch audience level for paid shows

For a show whose channel platform is `twitch`, the purchase flow reads the creator's audience in two calls:

1. Get Users resolves the login to the numeric user ID.
2. Get Channel Followers returns the follower `total`.

Both use an app access token, which needs no creator consent. The result is recorded as `source: "read"` for `twitch`, with the numeric ID as the channel identity, and is placed into the existing audience levels. If the read fails or Twitch is unavailable, the creator falls back to the manual "confirmed" path (L23). No Twitch token or creator credential is stored. The app client secret lives in the backend's secret configuration.

### Entry and exit

- **Entry:** the host dashboard's video panel, for a show whose channel platform is `twitch`, defaults the first destination to Twitch.
- **Exit:** after "Start broadcast", the host stays on the dashboard with the per-destination status. A failure keeps the form filled, except the keys, and shows which destination failed.

## Acceptance Criteria

### AC: preset

Given a video show with channel platform `twitch`, when the host opens the video panel, then the first destination defaults to Twitch with the confirmed ingest URL pre-filled. The help line names where the key is, and submitting sends the same `{url, key}` body as Custom RTMP.

### AC: simulcast

Given Twitch and YouTube as two destinations, when the host starts the broadcast, then one Daily stream reaches both. Given a duplicate or case-equivalent Twitch endpoint, the request is refused with no stream started.

### AC: ingest

Given the provider test's Twitch run on a test channel, when a stream runs for the bounded test length, then Twitch Inspector shows a healthy stream with a keyframe interval of 2 seconds or less and a bitrate inside the ingest limit. The disconnect count is recorded.

### AC: status

Given two live destinations, when the Twitch destination is cut, for example by a revoked key, then the host sees Twitch as retrying or failed while YouTube stays live. No stream key or ingest URL with its key appears in the UI, the logs or the error responses.

### AC: consent

Given a show with a Twitch destination, when a caller is asked for broadcast consent, then the wording names Twitch and states that Twitch keeps its own recording.

### AC: audience

Given a Twitch channel, when the creator requests a paid-show offer, then the follower total is read with an app token and mapped to an audience level. Given a Twitch read failure, the creator is offered the manual confirmation path, and no level is guessed.

## Open Questions

- Which ingest URL should the preset use: the global `rtmps://live.twitch.tv/app`, or the nearest regional ingest from Twitch's ingest list? Confirm in the provider test.
- Do Twitch's current simulcasting guidelines allow Affiliates and Partners to stream the same show to YouTube at the same time, and with what conditions? This must be confirmed before the preset ships.
- Does Daily's RTMP encoder let us set the keyframe interval and bitrate, or must we accept its defaults? This is a provider-test item.
- Should a Twitch follower total map to the same audience levels as YouTube subscribers, or does Twitch need its own thresholds? This is a pricing decision.
- Does the Twitch audience reader need its own approval for the app's client credentials and rate limits?

---
*This document follows the https://specscore.md/feature-specification*
