---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Private follow-up rooms

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/private-follow-up-rooms?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/private-follow-up-rooms?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/private-follow-up-rooms?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/private-follow-up-rooms?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

Private follow-up rooms are required for the AskStage MVP. A host or moderator can move selected on-air participants into a private group follow-up. A caller whose turn ends sees a thank-you and can join an invitation or leave.

## Problem

After an on-air conversation, an organizer may need to thank a caller, arrange a prize, or speak privately with several callers. The next conversation on stage should be able to begin while each group waits for its organizer.

## Behavior

Before the show, the host can set a plain-text closing message. The default is “Thank you for joining the show!” Clearing the custom message restores the default. When a turn ends normally, the caller sees the message and can leave. A connection error alone does not establish that a turn ended.

From the live dashboard a current host or moderator selects one or more displayed on-air people, picks an existing open room for that show or names a new room, and confirms the transfer. The group moves together. An outdated selection asks the moderator to refresh. Everyone else stays on air. An ordinary end of turn creates no room.

Each selected participant, including an on-air staff member, receives the thank-you and an invitation to the same dedicated room. Self-selection grants only personal invitee access. After refresh the caller sees the same closing message alongside any current invitation. Each can join or decline independently. Before enabling their microphone or camera, they can see that the room is private and may already contain other invitees. The waiting view lets them leave while the organizer finishes a previous follow-up. Refreshing the page restores the current invitation. Declining, leaving, or closing the room does not return someone to the stage.

An organizer holding the show's **follow-upper** role can see the open follow-ups and join the relevant group. A host or moderator can transfer participants, but entering as staff requires the follow-upper role. Roles are rechecked on admission and reconnect. Entry to a room as an invitee grants no staff permissions.

AskStage stores the room under its show, a pointer on the selected caller’s existing show-person record, and the optional thank-you in show settings. Meetingus provides separate private media for each room. Before private media starts, new source admissions are blocked across devices, reusable source credentials are exhausted or invalidated, and the provider confirms the person is absent from the source call. If the source restarts or the evidence is incomplete, the caller can wait with microphone and camera disconnected or leave. The same exclusion applies in reverse before returning to air and when an organizer switches private rooms. Follow-up media is excluded from the broadcast and show recording. Returning to air requires a fresh, separate broadcast action and consent.

Only a host or moderator authorized to transfer sees the on-air participant references in the follow-up board. A follow-upper can list open rooms. A caller without a staff role sees only their own invitation. Every transfer checks the acting user's current role, and every room entry checks the caller's own invitation or current follow-upper role.

A room can retain up to 256 entries in total across its current members and successful transfer receipts. Leaving removes the member after confirmed departure. The receipt stays for the lifetime of the room record so a retry after a lost response can still identify the original transfer, including after the caller leaves. If a new transfer would exceed the limit, the whole group stays on air and the organizer can choose a different room.

## Acceptance Criteria

- **FU-01 · Transfer a group.** With A, B and C on air, moving A and C to a new room leaves B live. A and C receive invitations to the same room. Retrying after a lost response creates no second room or invitation.
- **FU-02 · Reuse a room.** A moderator can add another on-air participant to the same open room. A closed room or a room belonging to another show is refused. A stale selection changes nobody's placement.
- **FU-03 · Wait and join.** While a follow-upper is with group one, group two can wait, refresh or leave. The follow-upper can finish with group one and join group two. Neither room can hear or see the other.
- **FU-04 · Access.** A caller can access only their invitation. Test a spectator, a host without the follow-upper role, a follow-upper from another show and a revoked role on reconnect. None can use staff admission to that room.
- **FU-05 · Media isolation.** In a provider-backed show with a broadcast and recording, verify that the selected callers leave the live layout before private media starts. Verify public audio, video and the resulting recording against identifiable private audio and video. When confirmation is unavailable, the UI keeps the caller waiting and offers an exit.
- **FU-06 · Thank-you.** Ending a call without a transfer displays the default or the host's previously saved text. Verify a custom message, a cleared message, literal rendering of markup and a failed save. An unrelated viewer sees no end-of-call screen.
- **FU-07 · Recovery.** Exercise simultaneous transfers, host and caller reconnects, duplicate confirms, a declined invitation and an organizer leaving. Recheck room membership on each entry. Leaving a follow-up never silently returns anyone to air.
- **FU-08 · Private discovery.** The public board, public show responses and room links disclose no private roster, invitation, provider token or caller account ID. An idle spectator does not poll for follow-ups.
- **FU-09 · Switch rooms across devices.** With an organizer connected to group one in two tabs, request group two, then replay a delayed admission to group one. Verify group one loses both connections and cannot receive private speech from group two, even after a provider restart. Repeat the source exclusion check on a return to the public stage.
- **FU-10 · Staff transfer and refresh.** A moderator selects themselves and one caller. Each sees the configured thank-you and a personal invitation after refresh. The moderator's personal invitation gives no right to inspect or join unrelated rooms as a follow-upper.

## Open Questions

None at this time.

---
*This document follows the https://specscore.md/feature-specification*
