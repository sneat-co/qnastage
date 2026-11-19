---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: AskStage partner channel destinations

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-partner-destinations?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-partner-destinations?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-partner-destinations?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-partner-destinations?op=request-change) |
**Status:** Draft
**Date:** 2026-11-19
**Owner:** alex
**Source Ideas:** askstage-partner-channel-destinations
**Supersedes:** —

## Summary

A host can let one partner stream the host's AskStage show live to the partner's own YouTube or Twitch channel. The partner adds their channel from their own browser, so the host never sees, receives or stores the partner's stream key.

## Problem

AskStage can send one show to several channels (product spec R8.8a), but a destination is added with that channel's ingest URL and stream key. For a partner's channel, the partner must give the host a credential that lets anyone stream to their channel until it is reset. The public guide currently mitigates this with advice ("share it only with you, and create a new one after the show"), which relies on people remembering.

## Behavior

### Granting the partner role

- On a show they host, the host can mark one person as the show's **channel partner**: an accepted guest, or someone invited by a partner link (Invitus, like a guest link, R7.1).
- The grant is per show and allows one thing: adding, stopping and re-adding one destination for that show. It gives no host, cohost or moderator authority (R6.1).
- The host can withdraw the grant at any time. Withdrawing stops the partner's destination if it is running.

### Connecting the partner's channel

- Signed in, the partner opens the show's backstage view and chooses **Stream to my channel**.
- The partner picks the platform (YouTube or Twitch), gives the channel's public link, and pastes their ingest URL and stream key.
- The partner confirms, naming the channel: "Stream this show live on [channel]". The confirmation is per show.
- The ingest URL and key live only in the partner's browser memory. They are not put in browser storage, not sent to the host's browser and not stored on the server.
- AskStage reads the partner channel's public audience size, the same way it does at checkout. The show's size must cover the larger of the two channels (DECISIONS L34).
- If the partner channel is larger, the host can upgrade this one show by paying the difference between the two sizes' per-show prices for the same offer the show came from (single show, pack, weekly or monthly plan). Each offer's discount is a fixed amount off the single-show price, so the difference is the single-show price difference: €10 per size step. The upgraded show gets the larger size's room allowance (L31).
- **First slice:** no upgrade charge exists yet. Until it does, a larger partner channel is refused with a plain explanation, and the host can book the show at the right size instead.

### Going live

- When the show goes live, the partner's browser, if connected, sends the target to AskStage, which adds it as an output of the show's stream (R8.8).
- If the partner connects after go-live, their output starts when they confirm, provided the provider supports adding an output to a running stream (Open Question 2). Until then the host sees "Waiting for partner".
- The show record stores only a label (platform and channel name), who added it, and its health. The target travels the same redacted path as the host's own: never stored, never logged, never in an API response, and failures are recorded as fixed codes.
- A failing partner output retries on its own and never disrupts the host's output or other outputs (R8.8).

### Stopping

- The partner can stop their output at any moment from the backstage view. The host's stream and other outputs continue.
- The host can remove the partner's output at any moment. The partner sees that it was removed.
- When the show ends, every output stops, and the partner's browser discards the target.

### What each side sees

- **Host:** each destination's label, who added it, and its health. Never the partner's URL or key.
- **Partner:** their own destination's state and health, and the show's preview like any guest backstage.
- **Audience:** no change. Each audience watches on the channel it follows, and everyone asks on the same AskStage page.

## Dependencies

- **Meetingus** owns the streaming port and multi-destination outputs (product spec R8.8, DECISIONS B083).
- **Invitus** owns the partner link, as for guest links (R7.1).
- **Spaceus** roles stay the source of host authority. The partner grant is a per-show permission, not a new roles store (R6.1).
- The show record's `stream.destinations` gains fields (who added a destination, its kind). New or changed stored fields follow the data storage principles and need the owner's approval of the layout first.

## References

- Idea: [askstage-partner-channel-destinations](../../ideas/askstage-partner-channel-destinations.md)
- Plan: [askstage-partner-destinations](../../plans/askstage-partner-destinations.md)
- [ASKSTAGE_PRODUCT_SPEC.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/ASKSTAGE_PRODUCT_SPEC.md) R6.1, R6.7, R7.1, R7.4, R8.8
- Current code, `sneat-co/askstage` at `03f1039`: `backend/api4askstage/video_start.go` (`VideoStartBody`), `backend/facade4askstage/video.go` (`StreamTarget` redaction), `backend/dbo4askstage/records.go` (`ShowStream`, `StreamDestination`)

## Acceptance Criteria

### AC: partner-grant-is-scoped

Only the person the host granted the channel-partner role for this show can add a partner destination to it. The grant allows nothing else: that person cannot change questions, callers, other destinations or show settings. A withdrawn grant stops the running partner output and refuses new attempts.

### AC: key-never-reaches-host

During and after a show with a partner destination, the host's API responses, client state, notifications and exports contain the destination's label and health, and never the partner's ingest URL or stream key.

### AC: key-never-stored-or-logged

After a partner adds, restarts and stops a destination, no stored record, log line, error message or telemetry event contains the ingest URL or stream key. Provider errors are recorded as fixed codes.

### AC: partner-confirms-each-show

A partner output starts only after the partner confirms, naming the channel, for this show. A grant or a confirmation from an earlier show does not start an output.

### AC: outputs-fail-and-stop-independently

When the partner output fails, retries or is stopped by the partner or the host, the host's output and any other outputs keep streaming without interruption.

### AC: host-can-remove

The host can remove the partner output at any time. It stops within the provider's stop time, and the partner sees that the host removed it.

### AC: bracket-covers-partner-channel

Before a partner output starts, the partner channel's public audience size is checked against the show's size. If the partner channel is in a larger bracket, the output does not start. Before the upgrade charge exists, the host and partner see why. Once it exists, the host is offered the one-show upgrade.

### AC: upgrade-charges-the-difference

An upgrade of one show charges exactly the per-show price difference between the two sizes for the offer the show came from, once, and moves that show (and only that show) to the larger size and its room allowance. A retried or duplicate upgrade charges once. A show cancelled before it goes live returns the upgrade charge under the same rules as a directly charged single show.

## Open Questions

1. **Decided (L34):** the show's size must cover the larger channel, and the host upgrades one show by paying the per-show price difference for the same offer. Still open: the upgrade charge itself, a new one-off charge in Paymentus that does not exist yet, with its VAT, receipt and refund handling. Note that R8.8 key-based destinations have the same pricing gap today, because a key does not reveal its channel.
2. **Can the provider add or remove one output on a running stream?** Not confirmed for the current video provider. If it cannot, a late partner join restarts the stream, which interrupts the host's output.
   - *Recommended default:* confirm with the provider before Task 2. If it cannot, allow partner outputs only at go-live.
3. **Is streaming billed once per show or once per output?** Not confirmed.
   - *Recommended default:* one partner destination per show in the first slice, with its cost covered by the show's room allowance (DECISIONS L31) once priced.
4. **Content responsibility.** On YouTube's own Go Live Together, the host channel is responsible for what a guest does on stream. With a partner destination, the partner's channel carries content it does not control.
   - *Recommended default:* the partner's confirmation says this plainly, and the partner keeps the stop control. Legal wording is for the adviser.
5. **Phase 2: connect by signing in to YouTube or Twitch.** Platform API apps, consent screens and stored tokens.
   - *Recommended default:* plan it after the first slice ships and partners use it.

---
*This document follows the https://specscore.md/feature-specification*
