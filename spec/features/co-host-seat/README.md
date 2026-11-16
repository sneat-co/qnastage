---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Co-host seat — one show's board for a person outside the Space

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

An organiser adds a co-host (for example a freelancer hired from a job post) to one dated show: picks or creates a contact, picks host or moderator, copies a link. The co-host opens the link, signs in, and gets that show's board. They never join the Space. The role stays on the show's calendar entry keyed by contact; the person's user ID is listed on that entry's `userIDs`. The invite is a token only: the role on the entry decides, so removing the role kills the link with no invite lookup.

## Problem

Today host and moderator must be Space members (`calendarius` `show_role_grants.go:298`, identity rule `:162-193`). Owner decisions (2026-11-16, verbatim, not reopened):

- "We actually don't need to add user to space to give access. User can be added to specific records - check userIDs on happening record. We can add user on happening without adding to space. Same for one of a series - can add to happening adjustment."
- "I think roles  by contact is right way to do as this way you can assign roles to a not yet registered user and you can always lookup contact id by user id and vice versa"
- On relaxing "hosts and moderators must be members" to "a Space member, or a contact whose user is in this happening's userIDs": "All right and 1 approved. Yes, a user can be linked only to a single contact in a space."
- "1 - host on specific date is needed. I will have  weekly calls and need to assign different co-hosts for each day. Or have a permanent one for the recurring happening. We should have a way indicate a person assigned to recurring happening will not participate in a specific instance."
- On the day-record fields: "What I want is indication user was excluded or declined participate from the given event. I think we should have id and reason code and maybe a comment." Then "Approved" (`related`, `userIDs`, `notParticipating` on `days/{date}.happeningAdjustments.{happeningID}`, 20 each), and "Yes to related  if it is existing linkage".
- "if we have restrictions on model level that can be verified without loading other data they should be in Validate on DTO type"; "Don't overcomplicate stuff."

### Facts that shape the design

| # | Fact (origin/main unless labelled) | Consequence |
|---|---|---|
| F1 | Every new happening copies the Space's `userIDs` (`happening_create.go:140`), the show entry too (`show_entries.go:105`); `HappeningDbo.Validate` requires a non-empty list (`happening_dbo.go:57`, `sneat-go-core` `with_user_ids.go`). | Keeping the copy on show entries is unsafe (F2); dropping it needs a scoped validation change. |
| F2 | contactus PR 152 (head 93b3bb4, unmerged): when `update_contact` leaves a bound contact with no Space role, the user leaves `space.userIDs` but the contact stays active, bound, with its brief, and gets no `excluded`/`ex-member` (`user_space_roles_sync.go:109-141`). | With the copy kept, such a former member is listed, not a member, bound to one active clean contact: the outsider rule would hand them back their host/moderator role, and a non-contributor moderator would gain moderation (D10 bypass). Reachable by a membership manager's role edit; whether a member can do it to their own contact was not verified. So the copy must stop on show entries. |
| F3 | No AskStage show entry exists in production yet: AskStage's host wiring is sneat-go PR 1399 (`askstage-wiring`, unmerged); the owner approved one read-only query to confirm zero before deploy. | Dropping the copy on show entries needs no migration. |
| F4 | `archive_contact`, `delete_contact`, `set_contacts_status archived/deleted` set the status and remove the brief for every contact, non-members included (PR 152 `archive_contact.go:48`, `set_contact_status.go:95`); round 2's finding 4.1 was true at 3638f35, not at the head. `remove_space_member` removes the brief (`remove_member.go:65`). A second brief bound to the same user is refused (`user_binding.go:34`). | A removed, archived or deleted co-host contact gives nothing. PR 152 is a prerequisite. |
| F5 | No contactus function binds a user to a contact without making them a member (PR 152 exported functions). | One new contactus operation (K1). |
| F6 | CommittedMe mints spaceless MASS invites with a product-owned `targetType`, an HMAC-derived reserved ID and a 10-letter PIN, `Limit` 1 for single use, through `CreateMassInviteWithID`, and claims them with `ClaimInvite` (`sneat-go` `pkg/modules/commitius/committedme_cm_invites.go:32-53,133-143,392-411`). Its own state, not the invite, is the authority. | AskStage copies this exactly. No invite gate is used. |
| F7 | Public routes cannot reach such an invite: `accept_personal_invite` and `GET personal_invite` refuse a mass invite (`claim_personal_invite.go:766-771`, `get_personal_invite.go:87`); `join_info` refuses a non-numeric PIN before reading (`join_info.go:32`); `create_mass_invite` refuses a product-owned type (`create_mass_invite.go:105`); no public route calls `ClaimInvite`. Invites are not browser-readable (no `userIDs`/`spaceIDs`; `firestore.rules:278-301`). | DataTug's `join_info` flow is untouched. |
| F8 | A role key stores `created.at` (RFC 3339) and `created.by`; removing and re-adding a role stamps a new `created` (`show_role_grants.go:348-366`). | The invite ID is derived from that stamp, so a re-grant gets a new link and the old one dies. |
| F9 | `authorize()` lets a moderator act only with the Space `contributor` role (D10, `facade.go:227-228`); the roles port returns only `[]string` (`facade.go:114`). | The port must say "outsider" (calendarius decides it against `space.userIDs`). |
| F10 | AskStage reads only single, marked show entries (`show_entry_readers.go:120`); a planning show has no entry until dated (`dating.go:143-156`); `ResolveCode` refuses planning (`create_show.go:352`). | Recurring AskStage shows do not exist; per-date roles wait. |
| F11 | `days/{date}` has no top-level `userIDs` and is readable by every Space member (`calendar_day.go:24-26`, `firestore.rules:170-208`). Cancelling a slot adjustment deletes the whole happening adjustment when no slot is left (`happening_slot_adjust.go:57-59`, `happening_cancel_revoke.go:88-92`, `adjustments.go:15`). | A comment there is member-readable; cancel must keep the new fields. |

## Behaviour (normative)

#### REQ: add-cohost

On the planned show page (owner/admin only, unchanged) "Add a co-host" picks an existing contact or creates one, then picks host ("co-host") or moderator. Offered only when the show has a calendar entry and is planning, scheduled or live. A contact bound to a Space member gets the role at once (member path). Any other contact is shown "invited" with "Copy link". The page lists each co-host as invited or joined, with Remove; a member moderator without the Space `contributor` role is marked "needs contributor". Example: the owner adds the new contact "Sam" as moderator of the dated "Monday Q&A"; the page shows "Sam — invited — Copy link".

#### REQ: cohost-preview

"Copy link" (owner/admin, for a non-member contact holding the role) returns the same link every time for the same grant; it carries only an invite ID and PIN. Opening the link shows the show's title, its date and the granter's display name, and nothing else; a wrong, unknown or dead link gets one answer, "This invitation is no longer valid". Signed out the action is "Sign in to help run this show"; signed in it is "Join as co-host".

#### REQ: cohost-claim

Joining binds the user to the contact and lists the user on the entry, and writes nothing to the Space, its member list, or the user record. A second person with the same link is refused; the same person again succeeds and lands in the same place: the board for a published show, else "You are added; the board opens when the show is published — open this link again then".

#### REQ: cohost-board

The co-host uses the existing board and levels: host level presents, finishes, opens/closes submissions and ends (Decision 1); moderator level approves, rejects and hides. Nothing else in the Space is visible to them: the organiser routes answer "show not found" (`plan.go:82-91`), their account lists no Space, and AskStage records are backend-only.

#### REQ: cohost-remove

Remove drops the contact's host and moderator keys and its bound user's ID from the entry in one transaction. The next board call is refused and the link answers "no longer valid". The contact and its binding stay. If a link reached the wrong person: Remove, archive that contact, add a new one.

## Access rule (normative)

#### REQ: member-path

A Space member's roles are resolved exactly as today. A member is never listed on a show entry and never counted.

#### REQ: outsider-path

A user holds the role their contact holds on a show entry as an outsider only when ALL hold: (1) the user is not in `space.userIDs`; (2) the user is in the entry's `userIDs`; (3) exactly one brief in `spaces/{s}/ext/contactus` is bound to the user, whatever its roles (PR 152 rule); (4) that brief and the contact document hold no Space role at all (no well-known contactus member role, so neither `excluded` nor `ex-member`), and the document exists, is active and has the same `userID`; (5) that contact holds host or moderator on the entry. Anything else holds nothing. The roles port answers `{roles, outsider: true}`.

| Person | Can do |
|---|---|
| Listed outsider passing (1)-(5) | Their level on that one show, nothing else. |
| Never-member with no seat | Nothing. |
| Member, then leaves (any route) | Nothing as outsider: members are never listed. Re-added only through a new link. |
| Ex-member re-hired as co-host | Possible only if their contact holds no Space role and they claim a new link. A contact still marked `ex-member` is refused at Add. |
| Outsider later made a member | Member path (1 fails); the listing stays until Remove and applies again only if they stop being a member with a contact that holds no Space role. |

#### REQ: show-entry-userids

AskStage show entries are created with empty `userIDs`, which then holds only claimed outsiders. `HappeningDbo.Validate` allows an empty list for an entry carrying a managing-extension show marker and still refuses blank or duplicate IDs; every other happening is unchanged. Caps: at most 20 listed users, and at most 20 contacts holding host or moderator that are not the contact of a Space member.

#### REQ: d10

An outsider moderator passes the moderator level of that show without the contributor role (Decision 2). A member moderator still needs `contributor`. Only `outsider: true` from the port relaxes D10, and the port sets it only when the user is not in `space.userIDs`.

## Grant, link, claim, removal (normative)

#### REQ: grant

A new calendarius port operation `AddCohost(tx, ref, actor, contactID, role)` is the only path that gives host or moderator to a non-member. AskStage reads the show first and refuses unless it is planning (dated), scheduled or live. The operation applies the existing who-may table (`show_role_grants.go:213-232`). The target is either the member contact of a Space member (today's rule), or a contact that is active, has a brief, holds no Space role, and is unbound or bound to a user who is not in `space.userIDs` and has no other brief. It refuses when the 20-contact cap is full. It writes the role key with `created` stamped (`stampShowRoles`) through `SaveHappeningUpdates` (relatedIDs rebuilt, version +1, `worker.go:154-162`). It never lists a user: listing happens only by claim (Decision 3).

#### REQ: invite-envelope

The sneat-go AskStage adapter mints through `CreateMassInviteWithID` with ID = `"mi_"` + base64url(first 24 bytes of HMAC-SHA256(key, length-prefixed `askstage_cohost`, spaceID, showID, contactID, role, created.at)), as CommittedMe does. The envelope: `type: mass`, `channel: link`, `limit: 1`, no `spaceID`, `targetType: askstage_cohost`, `targetIDs: [spaceID, showID, contactID, role, created.at]`, `from.userID` = `fromUserID` = the key's `created.by`, a 10-letter crypto/rand PIN, no expiry. A replay returns the stored envelope and PIN. Invitus gains the constant `askstage_cohost` in `IsProductOwnedTargetType` and the `targetType` list of `InviteDbo.Validate`; nothing else changes in invitus.

#### REQ: invite-check

Preview and claim first load the invite and refuse unless its ID is the HMAC of its own `targetIDs`, its type is mass with `limit` 1 and its PIN matches in constant time; then they refuse unless the show is planning, scheduled or live, and the entry holds `role` for `contactID` with exactly that `created.at`. Every refusal is the same "no longer valid" answer.

#### REQ: claim-steps

The claim first runs REQ invite-check (read only), then three idempotent steps; each is fail-closed alone (bound but unlisted grants nothing: outsider-path (2)) and a retry finishes the rest.

| Step | Transaction | Reads (all before writes) | Refuses when | Writes |
|---|---|---|---|---|
| 0 | invitus `ClaimInvite` (own) | invite | revoked, expired, used by another user (`claim_invite.go:142-163`) | invite `acceptedByUserIDs`, `acceptedCount` (same user: nothing) |
| 1 | AskStage | invite, show, entry, space, contactus record, contact doc | step 0 not done for this user; REQ invite-check fails; contact bound to another user; user has another brief; user in `space.userIDs`; contact holds a Space role or is inactive | contactus K1 `BindContactUserTx`: contact doc and brief `userID`, new `bindingGeneration`, authority event (already bound to this user: nothing) |
| 2 | AskStage | show, entry, space, contactus record, contact doc | as step 1, plus contact not bound to the user, or listing would exceed 20 | calendarius `ListCohostUser`: user into entry `userIDs` via `SaveHappeningUpdates` (already listed: nothing) |

#### REQ: removal

Calendarius `RemoveCohost(tx, ref, actor, contactID)` reads the entry, space, contactus record, actor's contact and target contact; applies the who-may table; drops the contact's host and moderator keys and removes the user bound to it (the contact document's `userID`, which survives archiving) from `userIDs`, through `SaveHappeningUpdates`. The invite is not touched: invite-check refuses it once the key is gone.

#### REQ: other-writers

| Writer | Rule |
|---|---|
| `add_participants` (`happening_contact_add.go:53`) | Unchanged: host/moderator only to member contacts. No outsider seat can be made here, so no cap or lifecycle bypass. |
| `remove_participants` (`happening_contact_remove.go:70`) | Unchanged authority; on a show entry it also removes the removed contact's bound user from `userIDs` in the same write (shared helper with RemoveCohost). |
| Linkage routes (`happening_linkage_policy.go:134`) | Refuse managed entries already; unchanged. |
| Calendar cancel, delete_slot, slot adjust | Refused on managed entries already (`GuardManagedEntry`); unchanged. |

#### REQ: lifecycle

| Event | Effect |
|---|---|
| Planning, no date | No Add (no entry). |
| Planning, dated / scheduled / live | Add, link, claim allowed. Claim in planning lands on "board opens when published". |
| Publish, ChangeShowDate | Roles and listing unchanged (schedule writes do not touch `related` or `userIDs`). |
| RemoveShowDate, DeleteShow | The entry is deleted with every role and listing; links die by invite-check. The page warns "this also removes N co-hosts". |
| Cancel | Entry kept; the board shows the cancelled state, hide still works; links die (state check). |
| End | Entry kept; the board answers for hiding; links die (state check). |

#### REQ: contact-changes

| Change (contactus PR 152 head) | Effect on a seat |
|---|---|
| Archive, delete, status archived/deleted | Brief removed: rule (3) fails. Remove still finds the user via the document. |
| Roles set to `excluded`/`ex-member`, or any Space role added | Rule (4) fails. |
| Made a member (`space.userIDs`) | Member path; listing inert. |
| Another brief bound to the same user | Refused by PR 152 (`user_binding.go:34`). |
| A plain member archives an unbound invited contact via `set_contacts_status` | Possible (no binding, no gate in PR 152); the pending seat dies. Denial only, no escalation. |

## One date of a recurring happening (normative, later slice)

#### REQ: per-date-model

For date D of a recurring happening: roles(D) = series roles minus `notParticipating(D)` plus `related(D)`. A contact may be in at most one of `related(D)` and `notParticipating(D)`; a write that would put it in both is refused, so precedence never arises. An outsider holds a role on D only if listed on the happening's `userIDs` or on `userIDs(D)` and passes outsider-path (3)-(4) and holds the role on D. Who may write `related(D)`/`userIDs(D)`: the who-may table evaluated on D (a date-only host may grant moderator on D only). Removing someone from the series leaves their per-date entries, each shown on its date. Example: a permanent co-host declines 2 March; Pat is added for that date only.

#### REQ: per-date-not-participating

`notParticipating(D)` maps contact ID to `{reason: declined|excluded|other, comment ≤200, by, at}`; it only removes. `excluded` and `other`: written and removed only by the Space's owner/admin. `declined`: by the contact's bound user for themselves, or by owner/admin; a self-recorded `declined` (`by` = the contact's user) may be removed by that user or owner/admin, any other entry only by owner/admin; overwriting counts as remove then add. Validate (DTO): reason in the list, comment length, `by`/`at` present, 20 entries.

#### REQ: per-date-preserve

`HappeningAdjustment.IsEmpty()` is false while `related`, `userIDs` or `notParticipating` is non-empty, so cancelling or revoking a slot adjustment deletes only the slot, and the day record is deleted only when nothing is left. `HappeningDbo.Validate` refuses the three fields on the happening's own `adjustments`.

## Stored data

| Record | Field | Status | Read / written by |
|---|---|---|---|
| `spaces/{s}/ext/calendarius/happenings/{showID}` | `userIDs` | EXISTING field; NEEDS APPROVAL A1 (show entries only: starts empty, means "claimed outsiders", validation relaxed) | R access, claim, removal; W claim step 2, removal |
| same | `related.contactus.contacts.{c}.rolesOfItem.host\|moderator` | EXISTING; NEEDS APPROVAL A2 (may name a non-member contact) | R access, link, preview, claim; W grant, removal |
| same | `relatedIDs`, `version` | EXISTING | W on every role or listing write |
| `spaces/{s}/ext/contactus` | `contacts.{c}.userID`, `.roles` | EXISTING; NEEDS APPROVAL A3 (a bound contact with no Space role) | R identity; W claim step 1 |
| `spaces/{s}/ext/contactus/contacts/{c}` | `userID`, `status`, `roles`, `bindingGeneration` | EXISTING (A3) | R identity; W claim step 1 |
| `spaces/{s}/ext/contactus/authorityEvents/{id}` | record | EXISTING | W claim step 1 |
| `ext/invitus/invites/{id}` | mass invite, `targetType: askstage_cohost` | EXISTING record; NEEDS APPROVAL A4 (new invite kind) | R preview, claim; W link (first), claim step 0 |
| `spaces/{s}/ext/askstage/shows/{showID}` | `state`, `title` | EXISTING | R grant, preview, claim, removal |
| `spaces/{s}` | `userIDs` | EXISTING, never written here | R access, grant, claim |
| `users/{uid}` | — | not read, not written | — |
| `spaces/{s}/ext/calendarius/days/{date}` → `happeningAdjustments.{h}` | `related`, `userIDs`, `notParticipating` | APPROVED 2026-11-16; NEEDS APPROVAL A5 for the "readable by members" consequence (Decision 5) | per-date slice only |

Example (after Sam claims a moderator seat):

```json
{"happenings/shw7": {"kind": "event", "type": "single", "version": 4, "userIDs": ["uSam"],
  "ext": {"askstage": {"kind": "show"}},
  "related": {"contactus": {"contacts": {"cSam": {"rolesOfItem": {"moderator": {"created": {"by": "uOwner", "at": "2026-11-16T12:00:00Z"}}}}}}}},
 "ext/contactus.contacts.cSam": {"userID": "uSam", "roles": [], "title": "Sam"},
 "ext/invitus/invites/mi_Qx…": {"type": "mass", "channel": "link", "limit": 1, "status": "pending", "pin": "kd7rmzq3pa",
  "targetType": "askstage_cohost", "targetIDs": ["spc1", "shw7", "cSam", "moderator", "2026-11-16T12:00:00Z"],
  "fromUserID": "uOwner", "acceptedByUserIDs": ["uSam"], "acceptedCount": 1}}
```

| Action | Document reads | Writes |
|---|---|---|
| Add (grant) | 6: show, entry, space, contactus, actor contact, target contact | 1 entry |
| Copy link | 3: show, entry, invite (plus today's organiser check) | 1 invite (first time only) |
| Preview | 4: invite, show, entry, contactus (granter's name) | 0 |
| Claim (check and all steps) | 15 | 5: invite, contact doc, contactus, authority event, entry |
| Board check per staff call | 4, as today for a member | 0 |
| Remove | 6 | 1 entry |
| Per-date role check (later) | +1: `days/{D}` | 0 |

No new collection, index or Firestore rules change (Decision 4 default). One new host secret: the invite-ID HMAC key (A6).

## Security

| Attack | Stopped by |
|---|---|
| Link sent to the generic personal claim or join_info | F7: mass type refused; non-numeric PIN refused before any read. |
| Forged or guessed invite | ID must be the HMAC of its targets; 10-letter PIN, constant-time compare; one answer for all refusals. |
| Removed or re-granted co-host's old link | invite-check needs the same role key and `created.at`. |
| Link forwarded | `limit` 1: a second user is refused at step 0. |
| Former member keeps a role via the listing | Members are never listed on show entries (show-entry-userids). |
| Non-contributor member gains moderation by leaving | Same; `outsider` is decided against `space.userIDs`. |
| Binding a user to an owner/admin contact | Grant and claim require a contact with no Space role. |
| Outsider seat made outside AskStage | Only `AddCohost` grants to non-members; `add_participants` stays member-only. |
| Outsider reads the Space | Not listed on `spaces/{s}`, no `users/{uid}` brief, AskStage records backend-only. They can read the one show entry only by knowing its Space and show IDs, which no AskStage answer gives; there is no collection-group index on `happenings.userIDs` (`firestore.indexes.json`). Content: title, schedule, `createdBy`, contact IDs and granter UIDs in `related`, other co-hosts' UIDs (Decision 4). |

## Build split

Prerequisites: contactus PR 152 (`contactus-sync-user-roles`, head 93b3bb4); sneat-go PR 1399 (`askstage-wiring`). Each step lands safely alone; steps 1-6 are the first usable slice (a hired co-host runs one single text show).

| Step | Repo | Content | Needs |
|---|---|---|---|
| 1 | calendarius | show-entry-userids (A1), outsider-path + port `outsider`, AddCohost, ListCohostUser, RemoveCohost, `remove_participants` cleanup, read-only co-host list reader | A1, A2 |
| 2 | sneat-core-modules | invitus constant `askstage_cohost` | A4 |
| 3 | contactus | K1 `BindContactUserTx` | PR 152 merged, A3 |
| 4 | askstage backend | ports, routes (add, list, link, remove, preview, claim), D10 with `outsider`, all against fakes | 1-3 for wiring only |
| 5 | sneat-go | wire ports and invite adapter; HMAC key | PR 1399, A6, steps 1-4 |
| 6 | askstage frontend | add step, list with states, Copy link, preview, claim landing | step 5 deployed |
| 7 | calendarius | per-date fields, rules and preserve (A5) | Decision 5 |
| 8 | askstage | per-date co-host screens | recurring AskStage shows (not planned) |

## Decisions for the owner

1. **May an outside co-host end the show?** Host level can end. Options: (a) yes, host level unchanged; (b) end stays with organisers and member hosts; (c) offer outsiders moderator only. (a) is no new code but lets a hired stranger end the show. Default (a).
2. **D10 for an outside moderator.** D10 needs the contributor role, which an outsider cannot have. (a) outsider moderator passes for that one show; (b) outsiders may only be hosts. Default (a).
3. **Re-adding a person who joined an earlier show.** Example: Sam co-hosted last week; the organiser adds Sam's contact to this week's show. (a) a new link each time; (b) Sam is listed at once. (b) saves one click but lets whoever claimed the contact's first link get every later seat. Default (a).
4. **What a listed outsider could read in the browser.** See the Security table's last row. (a) accept, no change; (b) change `firestore.rules` so calendarius happenings and days are readable by Space members only, not by a listed user. (b) closes it at the cost of a rules change and tests. Default (a).
5. **The not-participating comment.** The day record is readable by every Space member, so "comment visible to organisers only" cannot hold there. (a) keep the comment, labelled "visible to members of this Space"; (b) drop the comment; (c) store it elsewhere (new storage). Default (a).

## Acceptance criteria

#### AC: add
**Requirements:** co-host-seat#req:add-cohost, co-host-seat#req:grant
(Every AC runs against in-memory fakes of the database and ports.) Owner/admin adds host or moderator to a dated planning, scheduled or live show; a member contact is joined at once; another contact is invited. Refused: undated, cancelled, ended; a non-organiser; a target with any Space role, inactive, without a brief, or bound to a user who has another brief or is a Space member; a 21st outsider contact. A refused call writes nothing.

#### AC: link-and-preview
**Requirements:** co-host-seat#req:cohost-preview, co-host-seat#req:invite-envelope, co-host-seat#req:invite-check
Copy link twice gives the same ID and PIN. Preview returns only title, date and granter name, signed out and in. A wrong PIN, a forged ID, a removed or re-granted role, a cancelled or ended show all get the same "no longer valid".

#### AC: claim
**Requirements:** co-host-seat#req:cohost-claim, co-host-seat#req:claim-steps
Claim binds and lists; `space.userIDs`, contact roles and `users/{uid}` are unchanged. The same user repeats with success; a second user is refused. Refused at step 1 or 2: no step 0 for this user, a Space member, a user with another brief, a contact bound to someone else or given a Space role, a removed role, a 21st listing. A failure after step 1 leaves the user with no access; a retry completes. A planning show lands on "board opens when published".

#### AC: board
**Requirements:** co-host-seat#req:cohost-board
An outside host presents, finishes, sets submissions and ends; an outside moderator approves, rejects, hides and is refused presenting. Neither reaches another show, the plans route, publish, cancel or Space settings.

#### AC: remove
**Requirements:** co-host-seat#req:cohost-remove, co-host-seat#req:removal
Remove drops the keys and the listing in one write; the next board call is refused; the link is dead; an archived co-host contact is removed the same way. A host may remove a moderator; a moderator may not remove anyone.

#### AC: access
**Requirements:** co-host-seat#req:member-path, co-host-seat#req:outsider-path, co-host-seat#req:show-entry-userids
A member's roles are as today. Each of outsider-path (1)-(5) failing alone gives no role. A new show entry has empty `userIDs` and validates; another happening with empty `userIDs` still fails validation.

#### AC: d10
**Requirements:** co-host-seat#req:d10
An outsider moderator passes; a member moderator without contributor is refused, and still holds nothing after setting their own roles to none.

#### AC: other-writers
**Requirements:** co-host-seat#req:other-writers
`add_participants` refuses host/moderator for a non-member contact; `remove_participants` on a show entry removes the bound user from `userIDs`; linkage routes refuse the show entry.

#### AC: lifecycle
**Requirements:** co-host-seat#req:lifecycle
RemoveShowDate and DeleteShow remove every seat and kill links; cancel and end keep the entry and kill links; publish and ChangeShowDate keep roles and listing.

#### AC: contact-changes
**Requirements:** co-host-seat#req:contact-changes
Archive, delete, `excluded`, `ex-member` or a new Space role on the co-host contact each end access at the next call.

#### AC: per-date
**Requirements:** co-host-seat#req:per-date-model, co-host-seat#req:per-date-not-participating, co-host-seat#req:per-date-preserve
Roles on D follow the formula; a contact in both lists is refused; a non-organiser cannot write or remove `excluded`/`other` or remove another person's entry; a person can set and clear their own `declined`; 21 entries are refused; cancelling a slot keeps the three fields; the fields on the happening's own `adjustments` fail validation.

## Out of Scope

- A list of "shows I co-host" for an outsider (needs a query and an index): they reopen the invite link.
- Paying co-hosts, a co-host directory, recurring AskStage shows.
- Any change to the organiser routes or to member grants.

## Open Questions

- Whether AskStage sends the link by e-mail or the organiser copies it; this spec assumes copy.

---

*This document follows the https://specscore.md/feature-specification*
