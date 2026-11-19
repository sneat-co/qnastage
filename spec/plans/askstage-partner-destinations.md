---
format: https://specscore.md/plan-specification
status: Draft
---

# Plan: AskStage partner channel destinations

**Status:** Draft
**Source Feature:** askstage-partner-destinations
**Date:** 2026-11-19
**Owner:** alex
**Supersedes:** —

## Summary

Deliver the first slice of partner channel destinations. A host grants one partner per show the right to add the partner's own YouTube or Twitch channel as an output. The partner's browser sends the ingest URL and key straight to AskStage at go-live, and the key is never stored, logged or shown to the host. Phase 2, connecting by signing in to the platform, is out of this plan. Tasks 1 to 9 are the small first slice: a larger partner channel is refused. Task 10 adds the one-show upgrade (L34), which needs a new Paymentus charge.

## Approach

- **Build on R8.8a.** Multi-destination streaming (R8.8a, Meetingus) is the base, and this plan assumes it exists.
- **Close the open questions first.** The provider facts (feature Open Questions 2 and 3) and the owner decisions (Open Questions 1 and 4) are settled before code, because they change the API shape.
- **Keep the existing secret path.** The partner's target uses the same ephemeral, redacted path as `StreamTarget` in `sneat-co/askstage`; no new secret store is built.
- **Storage first.** Stored-field changes to `stream.destinations` go through `sneat-co/sneat-datatug` and the owner's approval before any code reads or writes them.
- **Prove the secrecy.** Every task that touches the target adds a leak test: responses, records, logs and errors are searched for a known sentinel key.

## Tasks

### Task 1: Settle provider facts and owner decisions

**Verifies:** askstage-partner-destinations#ac:bracket-covers-partner-channel, askstage-partner-destinations#ac:outputs-fail-and-stop-independently
**Depends-On:** —
**Status:** planning

- Confirm with the video provider whether one output can be added to and removed from a running stream, and how outputs are billed.
- Open Question 1 is decided (L34). Ask the owner to decide Open Question 4 (the content-responsibility wording, with the adviser).
- Record the answers in `docs/askstage/DECISIONS.md` and in the feature, and drop the options that no longer apply.

### Task 2: Define the stored fields

**Verifies:** askstage-partner-destinations#ac:key-never-stored-or-logged, askstage-partner-destinations#ac:partner-grant-is-scoped
**Depends-On:** 1
**Status:** planning

- In `sneat-co/sneat-datatug`, extend the show record's `stream.destinations[]` with who added a destination and its kind (`host` or `partner`). Define the per-show channel-partner grant, stored either on the show or as an Invitus invite target.
- Update `docs/askstage/STORAGE_SHEETS.md` and get the owner's approval of the layout.
- Regenerate the `.firestore-collections.yaml` snapshot in `sneat-co/askstage`; never edit it by hand.

### Task 3: Partner grant and partner link

**Verifies:** askstage-partner-destinations#ac:partner-grant-is-scoped
**Depends-On:** 2
**Status:** planning

- Host actions: grant the channel-partner role to an accepted guest, invite a partner by link, and withdraw the grant.
- Use Invitus for the link, as for guest links (R7.1); reuse its revoke and expiry.
- The grant is checked on every partner call. Facade tests show that a partner cannot change questions, callers, other destinations or settings, and that a withdrawn grant refuses new attempts.

### Task 4: Partner destination in the stream port

**Verifies:** askstage-partner-destinations#ac:outputs-fail-and-stop-independently, askstage-partner-destinations#ac:host-can-remove, askstage-partner-destinations#ac:key-never-stored-or-logged
**Depends-On:** 1
**Status:** planning

- Add and remove a single output on the show's stream through the Meetingus streaming port.
- Retry an output on its own without touching the others (R8.8).
- Provider errors map to fixed codes.
- Add a fake provider for tests. A provider-backed test proves that stopping or failing one output leaves the others streaming.

### Task 5: Partner API

**Verifies:** askstage-partner-destinations#ac:key-never-stored-or-logged, askstage-partner-destinations#ac:key-never-reaches-host, askstage-partner-destinations#ac:partner-confirms-each-show, askstage-partner-destinations#ac:bracket-covers-partner-channel
**Depends-On:** 2, 3, 4
**Status:** planning

- Add endpoints in `sneat-co/askstage` `api4askstage` to start the partner destination (target, channel link, confirmation for this show) and to stop it.
- Reuse `StreamTarget` redaction and the unavailable-error handling of `startVideoShow`.
- Check the channel's audience against the show's size before starting (L34). In the first slice a larger partner channel is refused; Task 10 adds the upgrade.
- Store only the label, who added it, its kind and its health.
- Add a sentinel-key leak test across responses, the stored show, logs and errors.

### Task 6: Host API and view

**Verifies:** askstage-partner-destinations#ac:key-never-reaches-host, askstage-partner-destinations#ac:host-can-remove
**Depends-On:** 5
**Status:** planning

- The host's destinations list shows the label, who added it, its health, "Waiting for partner", and a Remove action.
- The partner is notified when the host removes the output.
- A client test proves the host's state never holds a target field.

### Task 7: Partner view

**Verifies:** askstage-partner-destinations#ac:partner-confirms-each-show, askstage-partner-destinations#ac:key-never-stored-or-logged
**Depends-On:** 5
**Status:** planning

- Add a backstage panel in the runtime library: platform, channel link, ingest URL and key, the per-show confirmation, live state and health, and a Stop action.
- Hold the target in component memory only: no browser storage, no URL, no analytics. Discard it when the show ends or the partner leaves.
- Follow the Sneat web UI flow checklist: entry from the backstage view, exit back to it, and recoverable failure states.

### Task 8: Security review and pilot

**Verifies:** askstage-partner-destinations#ac:key-never-reaches-host, askstage-partner-destinations#ac:key-never-stored-or-logged, askstage-partner-destinations#ac:outputs-fail-and-stop-independently
**Depends-On:** 6, 7
**Status:** planning

- Run a security review of the diff, focused on where the target travels.
- Run one joint pilot show with a real partner channel on YouTube and one on Twitch.
- Measure what the idea's evidence threshold asks for: partner flows started and finished, and partners who stopped their own output.

### Task 9: Public site update

**Verifies:** askstage-partner-destinations#ac:key-never-reaches-host
**Depends-On:** 8
**Status:** planning

- In `sneat-co/sneat-sites`, update `askstage.tv/guides/grow-as-ama-guest/` ("Bring your show to another channel") and the How it works "Going live" section: the partner adds their own channel, and no stream key is shared.
- Translate the change into all five locales. Deploy only when the feature is live.

### Task 10: One-show upgrade charge

**Verifies:** askstage-partner-destinations#ac:upgrade-charges-the-difference, askstage-partner-destinations#ac:bracket-covers-partner-channel
**Depends-On:** 5
**Status:** planning

- The upgrade is specified in the show payments feature, section "Upgrading one show", with AC `one-show-upgrade`. It is shared with redemption and single shows, so it is built once there; this task only wires it to partner destinations.
- In Paymentus, charge it as a direct one-off service charge tied to the show, with VAT, receipt and journal entries (gate G5 under L26 applies). No upgrade charge exists today; this is the largest open piece.
- In AskStage, move only that show to the larger size and its room allowance after settlement, and offer the upgrade where Task 5 refuses a larger partner channel.
- A referred creator's upgrade payment is a hosting payment for referral commission (L29).

## Open Questions

The owning Feature records the product questions. Plan-local: whether Task 4 lands in Meetingus (`sneat-co/sneat-work`) before AskStage consumes it, or behind an AskStage-side adapter first. The recommended default is Meetingus first, matching B083's ownership.

---
*This document follows the https://specscore.md/plan-specification*
