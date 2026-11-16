---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Co-host seat — one show's board for a person outside the Space

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

An organiser adds a co-host (for example a freelancer hired from a job post) to one dated show: picks or creates a contact, picks host or moderator, copies a link. The co-host opens the link, signs in, and gets that show's board. They never join the Space. The role stays on the show's calendar entry keyed by contact; the person's user ID is listed on that entry's `userIDs`. The role key carries a seat: a random ID made at grant (the link is derived from it) and the contact's binding epoch, recorded at grant and re-recorded when the claim binds the contact. Removing the role removes the seat, so the link is dead for ever; any later change to the contact's binding, status or membership changes the epoch, so the seat is dead for ever, claimed or not. A well-known Space role added to the contact only suspends the seat: removing it again revives the seat (no epoch change).

## Problem

Today host and moderator must be Space members (`calendarius` `show_role_grants.go:298`, identity rule `:162-193`). Owner decisions (2026-11-16, verbatim, not reopened):

- "We actually don't need to add user to space to give access. User can be added to specific records - check userIDs on happening record. We can add user on happening without adding to space. Same for one of a series - can add to happening adjustment."
- "I think roles  by contact is right way to do as this way you can assign roles to a not yet registered user and you can always lookup contact id by user id and vice versa"
- On relaxing "hosts and moderators must be members" to "a Space member, or a contact whose user is in this happening's userIDs": "All right and 1 approved. Yes, a user can be linked only to a single contact in a space."
- "1 - host on specific date is needed. I will have  weekly calls and need to assign different co-hosts for each day. Or have a permanent one for the recurring happening. We should have a way indicate a person assigned to recurring happening will not participate in a specific instance."
- On the day-record fields: "What I want is indication user was excluded or declined participate from the given event. I think we should have id and reason code and maybe a comment." Then "Approved" (`related`, `userIDs`, `notParticipating` on `days/{date}.happeningAdjustments.{happeningID}`, 20 each), and "Yes to related  if it is existing linkage".
- "We should distinguish invites with security code (like password) for joining and referral invites … The invite to join should be always acruoned on page opened from the link or user need to enter security code manually"; "if we have restrictions on model level that can be verified without loading other data they should be in Validate on DTO type"; "Don't overcomplicate stuff."

### Facts that shape the design

contactus PR 152 = `contactus-sync-user-roles`, head bad76d1 (round 6, unmerged). Other repositories: origin/main.

| # | Fact | Consequence |
|---|---|---|
| F1 | Every new happening copies the Space's `userIDs` (`happening_create.go:140`), the show entry too (`show_entries.go:105`); `HappeningDbo.Validate` requires a non-empty list and `WithUserIDs.Validate` refuses only empty and blank IDs, not duplicates (`sneat-go-core` `with_user_ids.go:16-26`). | Show entries stop copying; validation changes for them only; duplicate refusal is new. |
| F2 | PR 152: `update_contact` that leaves no well-known Space role ends the membership through `endMemberships`: the brief stays, authority roles are stripped, the user leaves `space.userIDs` and the module `userIDs`, the epochs rotate (`membership_end.go:20-29,279-283,310`; description items 1, 4, 5). Round 6: a bound contact so ended gets `ex-member` on both copies (`update_contact_roles.go:200-207`); `remove_space_member` and archive add none. | After `remove_space_member` and a brief rebuild, or archive and reactivate, a former member is bound, active, briefed, with no Space role: without a further rule they look like a fresh outsider (B2). |
| F3 | No AskStage show entry exists in production (host wiring is sneat-go PR 1399, unmerged; the owner approved one read-only query to confirm zero before deploy). | No migration. |
| F4 | PR 152: archive, delete and status archived/deleted remove the brief for every contact of the cascade; `archive_contact` is `set_contacts_status archived` (item 2); `remove_space_member` removes the brief; giving a brief back (reactivate, `update_contact` rebuild) needs a membership manager (items 12-13); one brief per user (`refuseSecondUserBinding`, `user_binding.go:116-137`); a binding split between document and brief is read the safest way, `bindingOf`/`ownedBy`/`namesAnotherUser` (invariant 4); `ContactUserResolver` returns "" for an inactive, briefless, excluded or split contact (item 21). | Outsider checks read the binding the PR 152 way. |
| F5 | `RotateAuthorityGenerations` writes two fresh crypto/rand 16-byte epochs (`briefs4contactus/authority_generation.go:12-19`). contactus rotates them on every change of the contact's user, status or `member` role (`contact_worker.go:66-74`, `authority_events.go:284-290`) and in `endMemberships` whenever a bound user loses access (`membership_end.go:25-29,310`); in contactus only `endMemberships` removes a user from `space.userIDs` (`:283`). An authority event needs both epochs valid (`contract4contactus/authority_event.go:45-53`). | The contact's `bindingGeneration` recorded on the seat changes on any later membership transition: it carries B2 with no new contactus field. A binding written through contactus's own update path gives a legacy contact both epochs. |
| F6 | No contactus function binds a user without making them a member; the invite claim path appends the user to the contactus module `userIDs` (`claim_personal_invite.go:504-516`), and that list grants browser read of the whole contact roster (`firestore.rules:51-59,161-168`). | One new contactus operation (K1) that must never write that list. |
| F7 | CommittedMe mints spaceless MASS invites with a product-owned `targetType`, an HMAC-derived reserved ID, a 10-letter PIN, `Limit` 1, through `CreateMassInviteWithID` (`sneat-go` `committedme_cm_invites.go:32-53,133-143,392-411`). Public routes cannot reach them (`claim_personal_invite.go:766-771`, `get_personal_invite.go:87`, `join_info.go:32`, `create_mass_invite.go:105`); invites are not browser-readable (`firestore.rules:278-301`). | AskStage copies this. |
| F8 | `ClaimInvite` opens its own transaction around the unexported `claimInviteTx`, which takes an already-read invite (`claim_invite.go:59-130,165-169`); `validateClaimable` consumes the single use for the first user (`:142-163`). | Exporting the tx form lets the whole claim be one transaction: a refused claim consumes nothing. |
| F9 | A role key is `RelationshipRole{created{at,by}}` (`dbo4linkage/with_related.go:18-27`); `created.at` is RFC 3339 to the second (`show_role_grants.go:353`). | `created.at` cannot identify a grant: remove and re-add within one second repeat it (B1). |
| F10 | `authorize()` lets a moderator act only with the Space `contributor` role (D10, `facade.go:227-228`); the roles port returns only `[]string` (`facade.go:114`). Host-role changes are owner/admin only (`show_role_grants.go:213-232`). | The port must say "outsider". |
| F11 | AskStage reads only single, marked show entries (`show_entry_readers.go:120`); a planning show has no entry until dated (`dating.go:143-156`). `days/{date}` is readable by every Space member and its happening adjustment is deleted when its last slot goes (`calendar_day.go:24-26`, `happening_slot_adjust.go:57-59`, `adjustments.go:15`). | Per-date roles wait; cancel must keep the new fields. |

## Behaviour (normative)

#### REQ: add-cohost

On the planned show page (owner/admin only, unchanged) "Add a co-host" picks an existing contact or creates one, then picks host ("co-host") or moderator. Offered only when the show has a calendar entry and is planning, scheduled or live. A contact bound to a Space member gets the role at once (member path). Any other contact is shown "invited" with "Copy link". The page lists each co-host as invited, joined or ended (a seat that fails the outsider rule; "Remove to clear"), with Remove; a member moderator without `contributor` is marked "needs contributor". Example: the owner adds the new contact "Sam" as moderator of the dated "Monday Q&A"; the page shows "Sam — invited — Copy link".

#### REQ: cohost-preview

"Copy link" (owner/admin, for a non-member contact holding the role) returns the same link every time for the same seat; it carries only an invite ID and PIN. Opening the link shows the show's title, date and the granter's display name, and nothing else; a wrong, unknown or dead link gets one answer, "This invitation is no longer valid". Signed out the action is "Sign in to help run this show"; signed in it is "Join as co-host". The invite ID and PIN are never written to browser storage (local, session, IndexedDB, cookies): sign-in keeps the link page open (in-page or popup), and a person who lost the page opens the link again or types the code into "Enter code".

#### REQ: cohost-claim

Joining binds the user to the contact, lists the user on the entry and records the seat's epoch, in one transaction, and writes nothing to the Space, its member list, the contactus module `userIDs` or the user record. A second person with the same link is refused; a refused claim consumes nothing, so the right person can still claim. The same person again succeeds and lands in the same place: the board for a published show, else "You are added; the board opens when the show is published — open this link again then".

#### REQ: cohost-board

The co-host uses the existing board and levels: host level presents, finishes, opens/closes submissions and ends (Decision 1); moderator level approves, rejects and hides. Nothing else in the Space is visible through AskStage: the organiser routes answer "show not found" (`plan.go:82-91`), their account lists no Space, and AskStage records are backend-only. Browser read of the entry: Decision 4.

#### REQ: cohost-remove

Remove drops the contact's host and moderator keys (their seats with them) and every user either copy of the contact names from the entry's `userIDs`, in one transaction. The next board call is refused; the link answers "no longer valid" for ever. The contact and its binding stay. If a link reached the wrong person: Remove, archive that contact, add a new one.

## Access rule (normative)

#### REQ: member-path

A Space member's roles are resolved exactly as today; the member path ignores any listing or seat.

#### REQ: outsider-path

A user holds the role their contact holds on a show entry as an outsider only when ALL hold: (1) the user is not in `space.userIDs`; (2) the user is in the entry's `userIDs`; (3) exactly one brief in `spaces/{s}/ext/contactus` is bound to the user, and both copies of that contact name only this user (PR 152 `ownedBy`); (4) the document exists and is active, and neither the brief nor the document holds a well-known Space role (`SpaceMemberWellKnownRoles`, which includes `excluded` and `ex-member`; product roles are ignored); (5) the contact holds host or moderator on the entry; (6) that role key's `seat.gen` is set and equals the contact document's `bindingGeneration`. Anything else holds nothing. The roles port answers `{roles, outsider: true}`.

| Person | Can do |
|---|---|
| Listed outsider passing (1)-(6) | Their level on that one show, nothing else. |
| Outsider (seat claimed or not) later made a member, then leaving by any route | Member path while a member. Leaving rotates the epoch (F5), so (6) and the claim fail for good; a new seat needs Remove, Add and a new link. |
| Ex-member hired as co-host | Only on a contact with no Space role, through a new link. A contact holding `ex-member` is refused at Add. |
| Never-member with no seat | Nothing. |

#### REQ: show-entry-userids

AskStage show entries are created with empty `userIDs`, which then holds only claimed outsiders. `HappeningDbo.Validate` allows an empty list for an entry carrying a managing-extension show marker, refuses blank IDs as today, and refuses duplicate IDs (new check, F1); every other happening is unchanged. Caps: at most 20 listed users, and at most 20 contacts holding host or moderator that are not the contact of a Space member.

#### REQ: d10

An outsider moderator passes the moderator level of that show without the contributor role (Decision 2). A member moderator still needs `contributor`. Only `outsider: true` from the port relaxes D10, and the port sets it only when the user is not in `space.userIDs`.

## Grant, link, claim, removal (normative)

#### REQ: seat

`RelationshipRole` gains one optional field `seat: {id, gen}` (A7). `id`: 32 lowercase hex characters from crypto/rand, written only by `AddCohost` when it creates the key. `gen`: the contact document's `bindingGeneration` (32 lowercase hex), written by `AddCohost` with `id` (absent only for an old contact that has none), and rewritten once by the claim when K1 binds the contact, to the epoch K1 returns; never changed otherwise. `RelationshipRole.Validate` checks both formats and refuses `gen` without `id`. Every writer other than `AddCohost` and the claim refuses a request that carries `seat`, and keeps an existing key's `seat` unchanged. Removing the key removes the seat; a new key always gets a new `id`.

#### REQ: grant

A new calendarius port operation `AddCohost(tx, ref, actor, contactID, role)` is the only path that gives host or moderator to a non-member. AskStage reads the show first and refuses unless it is planning (dated), scheduled or live. The operation applies the who-may table (F10). The target is either the member contact of a Space member (today's rule, no seat), or a contact that is active, has a brief, holds no well-known Space role on either copy, and is unbound or owned (both copies) by a user who is not in `space.userIDs` and has no other brief. It refuses when the 20-contact cap is full or the contact already holds that role. It writes the key with `created` (`stampShowRoles`), a new `seat.id` and `seat.gen` = the target contact's `bindingGeneration` through `SaveHappeningUpdates` (relatedIDs rebuilt, version +1, `worker.go:154-162`). It never lists a user (Decision 3).

#### REQ: invite-envelope

The sneat-go AskStage adapter mints through `CreateMassInviteWithID` with ID = `"mi_"` + base64url(first 24 bytes of HMAC-SHA256(key, length-prefixed `askstage_cohost`, spaceID, showID, contactID, role, seat.id)). The envelope: `type: mass`, `channel: link`, `limit: 1`, no `spaceID`, `targetType: askstage_cohost`, `targetIDs: [spaceID, showID, contactID, role, seat.id]`, `from.userID` = `fromUserID` = the key's `created.by`, a 10-letter crypto/rand PIN, no expiry. A replay returns the stored envelope and PIN. Invitus gains the constant `askstage_cohost` (`IsProductOwnedTargetType`, `InviteDbo.Validate`) and an exported `ClaimInviteTx(ctx, tx, now, userID, invite, request)` that runs today's `claimInviteTx` on an invite the caller has read; nothing else changes in invitus.

#### REQ: invite-check

Preview and claim refuse unless the invite's ID is the HMAC of its own `targetIDs`, its type is mass with `limit` 1, its PIN matches in constant time, the show is planning, scheduled or live, and the entry holds `role` for `contactID` with `seat.id` equal to `targetIDs[4]`. Every refusal is the same "no longer valid" answer.

#### REQ: claim-transaction

The claim is ONE AskStage transaction; every read comes before the first write and every refusal before the first write, so a refused claim writes nothing and leaves the invite unconsumed.

| Reads | Refuses when (each: "no longer valid", nothing written) | Writes |
|---|---|---|
| invite, show, entry, space, contactus record, contact doc (6) | invite-check fails; invitus rules (`claimInviteTx`: revoked, used by another user); user in `space.userIDs`; another brief bound to the user; either copy of the contact names another user; contact inactive, briefless or holding a well-known Space role; the contact's `bindingGeneration` not equal to `seat.gen` (absent equals only absent; any transition since the grant rotated it, F5); a contact already owned by the user with no `bindingGeneration` (old data); listing would exceed 20 | invitus `ClaimInviteTx`: `acceptedByUserIDs`, `acceptedCount`. contactus K1 (unbound contact only). calendarius `ListCohostUser`: user into entry `userIDs`, and `seat.gen` = the epoch K1 returned when K1 bound the contact, via `SaveHappeningUpdates`. The same user already listed with `seat.gen` equal: nothing. |

#### REQ: k1-bind

contactus `BindContactUserTx(ctx, tx, spaceID, contactID, userID) (bindingGeneration string, err error)` is in-process only (no route) and returns the contact's `bindingGeneration` after its own write, from the record it updated in memory (Firestore allows no read after a write in the transaction); its authority is the claim transaction's checks, since the claimant is not a Space member (PR 152 invariant 1 governs contacts bound to another user; K1 never touches one). It refuses a contact that is inactive, briefless, holds a well-known Space role on either copy, or whose either copy names another user, and a user who has another brief (`refuseSecondUserBinding`). It writes only: the document's and the brief's `userID`, both epochs through contactus's update path (`applyContactUpdates`, so a legacy contact gets both, F5), and the authority event. It never writes `space.userIDs`, the contactus module `userIDs`, `users/{uid}`, roles or status. A contact already owned by the user: nothing written; it returns the current epoch.

#### REQ: removal

Calendarius `RemoveCohost(tx, ref, actor, contactID)` reads the entry, space, contactus record, actor's contact and target contact; applies the who-may table; drops the contact's host and moderator keys and removes from `userIDs` every user either copy of the contact names (the document's `userID` survives archiving), through `SaveHappeningUpdates`. The invite is not touched: its `seat.id` no longer exists.

#### REQ: other-writers

| Writer | Rule |
|---|---|
| `add_participants` (`happening_contact_add.go:53`) | Unchanged: host/moderator only to member contacts; refuses `seat`. |
| `remove_participants` (`happening_contact_remove.go:70`) | Unchanged authority; on a show entry it also removes the contact's users from `userIDs` (helper shared with RemoveCohost). |
| Linkage routes (`happening_linkage_policy.go:134`); calendar cancel, delete_slot, slot adjust | Refused on managed entries already (`GuardManagedEntry`); unchanged. |

#### REQ: lifecycle

| Event | Effect |
|---|---|
| Planning, no date | No Add (no entry). |
| Planning, dated / scheduled / live | Add, link, claim allowed. Claim in planning lands on "board opens when published". |
| Publish, ChangeShowDate | Roles, seats and listing unchanged. |
| RemoveShowDate, DeleteShow | The entry is deleted with every role, seat and listing; links die. The page warns "this also removes N co-hosts". |
| Cancel, End | Entry kept; the board shows the state, hide still works; links die (state check). |

#### REQ: contact-changes

| Change (PR 152 round 5) | Effect on a seat |
|---|---|
| Archive, delete, status, `remove_space_member`, `excluded`/`ex-member`, last Space role removed, made a member, reactivated, re-bound | The epoch rotates (F5): (6) and the claim fail for good, the seat claimed or not. |
| A Space role added without `member` (no rotation; `NewContactAuthorityState` tracks only user, status, `member`) | Reversible suspension: (4) and the claim fail while held; removing the role revives the seat with no new grant. For a bound contact, removing its last Space role adds `ex-member` (F2), which holds until a manager removes it. |
| Name or other profile edit | None. |
| Another brief bound to the same user | Refused (`refuseSecondUserBinding`). |
| A plain member archives an unbound invited contact | Possible (PR 152 gates bound contacts only); the pending seat dies. Denial only. |

Browser read lasts longer than the seat: Firestore's `isUserListedOnDoc()` looks only at the entry's `userIDs`, so a listed user can read that one entry until Remove, RemoveShowDate or DeleteShow, whatever the contact's state. The page shows such a seat as "ended — Remove to clear" (Decision 4).

## One date of a recurring happening (normative, later slice)

#### REQ: per-date-model

For date D: roles(D) = (series roles plus `related(D)`) minus every role of a contact in `notParticipating(D)` (A8: not-participating wins, so a date-only co-host can decline). An outsider holds a role on D only if listed on the happening's `userIDs` or on `userIDs(D)`, passes outsider-path (3)-(4) and (6), and holds the role on D. Who may write `related(D)`: the who-may table evaluated on D. The writer of `userIDs(D)` (date-only claim) is specified with step 8. Removing someone from the series leaves their per-date entries, each shown on its date.

#### REQ: per-date-not-participating

`notParticipating(D)` maps contact ID to `{reason: declined|excluded|other, comment ≤200, by, at}`; it only removes; removing the entry restores the person, a `related(D)` grant included. `excluded` and `other`: written and removed only by the Space's owner/admin. `declined`: by the contact's bound user for themselves, or by owner/admin; a self-recorded `declined` may be removed by that user or owner/admin, any other entry only by owner/admin. Validate (DTO): reason in the list, comment length, `by`/`at` present, 20 entries.

#### REQ: per-date-preserve

`HappeningAdjustment.IsEmpty()` is false while `related`, `userIDs` or `notParticipating` is non-empty, so cancelling or revoking a slot adjustment deletes only the slot. `HappeningDbo.Validate` refuses the three fields on the happening's own `adjustments`.

## Stored data

| Record | Field | Status | Read / written by |
|---|---|---|---|
| `spaces/{s}/ext/calendarius/happenings/{showID}` | `userIDs` | EXISTING field; NEEDS APPROVAL A1 (show entries: starts empty, means "claimed outsiders") | R access, claim, removal; W claim, removal |
| same | `related.contactus.contacts.{c}.rolesOfItem.host\|moderator` | EXISTING; NEEDS APPROVAL A2 (may name a non-member contact) | R access, link, preview, claim; W grant, removal |
| same | `….rolesOfItem.{role}.seat` `{id, gen}` | NEEDS APPROVAL A7 (new optional field on the shared role-key type; `gen` written at grant and at claim) | R access, preview, claim; W grant (`id`, `gen`), claim (`gen`) |
| same | `relatedIDs`, `version` | EXISTING | W on every role or listing write |
| `spaces/{s}/ext/contactus` | `contacts.{c}.userID` | EXISTING; NEEDS APPROVAL A3 (bound contact, no Space role; approved in principle 2026-11-16 for video-room callers) | R identity; W claim (K1) |
| `spaces/{s}/ext/contactus` | `userIDs` | EXISTING, never written here | — |
| `spaces/{s}/ext/contactus/contacts/{c}` | `userID`, `membershipGeneration`, `bindingGeneration` | EXISTING (A3) | R identity, seat; W claim (K1) |
| `spaces/{s}/ext/contactus/authorityEvents/{id}` | record | EXISTING | W claim (K1) |
| `ext/invitus/invites/{id}` | mass invite, `targetType: askstage_cohost` | EXISTING record; NEEDS APPROVAL A4 (new invite kind) | R preview, claim; W link (first), claim |
| `spaces/{s}/ext/askstage/shows/{showID}` | `state`, `title` | EXISTING | R grant, preview, claim, removal |
| `spaces/{s}`, `users/{uid}` | — | never written here (`space.userIDs` read) | R access, grant, claim |
| `spaces/{s}/ext/calendarius/days/{date}` → `happeningAdjustments.{h}` | `related`, `userIDs`, `notParticipating` | APPROVED 2026-11-16; NEEDS APPROVAL A5 (comment readable by members, Decision 5) and A8 (precedence) | per-date slice only |

Example (after Sam claims a moderator seat):

```json
{"happenings/shw7": {"kind": "event", "type": "single", "version": 4, "userIDs": ["uSam"], "ext": {"askstage": {"kind": "show"}},
  "related": {"contactus": {"contacts": {"cSam": {"rolesOfItem": {"moderator": {
    "created": {"by": "uOwner", "at": "2026-11-16T12:00:00Z"},
    "seat": {"id": "9f2c41d07ab35e6c8d10f4a2b7e95c3d", "gen": "4be1c0a9d2f7735e18a6c0b94d2e7f15"}}}}}}}},
 "ext/contactus.contacts.cSam": {"userID": "uSam", "roles": [], "title": "Sam"},
 "ext/invitus/invites/mi_Qx…": {"type": "mass", "channel": "link", "limit": 1, "pin": "kd7rmzq3pa", "targetType": "askstage_cohost",
  "targetIDs": ["spc1", "shw7", "cSam", "moderator", "9f2c41d07ab35e6c8d10f4a2b7e95c3d"], "fromUserID": "uOwner", "acceptedByUserIDs": ["uSam"], "acceptedCount": 1}}
```

| Action | Document reads | Writes |
|---|---|---|
| Add (grant) | 6: show, entry, space, contactus, actor contact, target contact | 1 entry |
| Copy link | 3: show, entry, invite (plus today's organiser check) | 1 invite (first time only) |
| Preview | 4: invite, show, entry, contactus (granter's name) | 0 |
| Claim (one transaction) | 6 | 5: invite, contact doc, contactus, authority event, entry (repeat: 0) |
| Board check per staff call | member 4 (as today); outsider 5 (+ contact doc) | 0 |
| Remove | 6 | 1 entry |
| Per-date role check (later) | +1: `days/{D}` | 0 |

No new collection, index or Firestore rules change (Decision 4 default). One new host secret: the invite-ID HMAC key (A6).

## Security

| Attack | Stopped by |
|---|---|
| Link sent to the generic personal claim or join_info | F7: mass type refused; non-numeric PIN refused before any read. |
| Forged or guessed invite | ID must be the HMAC of its targets; 10-letter PIN, constant-time compare; one answer for all refusals. |
| Old link after Remove and re-add (even in the same second) | The new key has a new random `seat.id`; the old invite names the old one. |
| Former member regains a seat through an old listing or an old unclaimed link | Leaving rotates the epoch; (6) fails, and the claim refuses because `seat.gen` (recorded at grant) differs; a replayed link cannot re-record `gen`. |
| Link forwarded, or opened by a wrong or ineligible account | `limit` 1; an ineligible claim is refused inside the one transaction and consumes nothing. |
| Claim leaks the contact roster | K1 never writes the module `userIDs` (F6). |
| Binding a user to an owner/admin contact | Grant, claim and K1 require a contact with no Space role. |
| Outsider seat made outside AskStage | Only `AddCohost` creates a seat; other writers refuse `seat`; `add_participants` stays member-only. |
| Invite code left in the browser | Never stored (cohost-preview). |
| Outsider reads the Space | Not listed on `spaces/{s}` or the contactus module, no `users/{uid}` brief, AskStage records backend-only. Readable: the one entry, only by knowing its Space and show IDs (no collection-group index on `happenings.userIDs`), until Remove: title, schedule, `createdBy`, contact IDs, granter UIDs, seats and other co-hosts' UIDs (Decision 4). |

## Build split

Prerequisites: contactus PR 152 (head bad76d1); sneat-go PR 1399 (`askstage-wiring`). Each step lands safely alone; steps 1-6 are the first usable slice (a hired co-host runs one single text show).

| Step | Repo | Content | Needs |
|---|---|---|---|
| 1 | sneat-core-modules | `RelationshipRole.seat` + Validate; invitus `askstage_cohost` and `ClaimInviteTx` | A4, A7 |
| 2 | calendarius | show-entry-userids, outsider-path + port `outsider`, AddCohost, ListCohostUser, RemoveCohost, `seat` refusal in other writers, `remove_participants` cleanup, co-host list reader | step 1, A1, A2 |
| 3 | contactus | K1 `BindContactUserTx` | PR 152 merged, A3 |
| 4 | askstage backend | ports, routes (add, list, link, remove, preview, claim), D10 with `outsider`, all against fakes; invite-check calls the invite port's ID check (no key in AskStage) | 1-3 for wiring only |
| 5 | sneat-go | wire ports; the invite adapter mints and checks the ID (HMAC) with the key injected from the host secret, as CommittedMe's adapter does | PR 1399, A6, steps 1-4 |
| 6 | askstage frontend | add step, list with states, Copy link, preview, Enter code, claim landing | step 5 deployed |
| 7 | calendarius | per-date fields, rules and preserve | A5, A8 |
| 8 | askstage | per-date co-host screens, `userIDs(D)` writer | recurring AskStage shows (not planned) |

## Decisions for the owner

1. **May an outside co-host end the show?** Host level can end. Options: (a) yes, host level unchanged; (b) end stays with organisers and member hosts; (c) offer outsiders moderator only. (a) is no new code but lets a hired stranger end the show. Default (a).
2. **D10 for an outside moderator.** D10 needs the contributor role, which an outsider cannot have. (a) outsider moderator passes for that one show; (b) outsiders may only be hosts. Default (a).
3. **Re-adding a person who joined an earlier show.** Example: Sam co-hosted last week; the organiser adds Sam's contact to this week's show. (a) a new link each time; (b) Sam is listed at once. (b) saves one click but lets whoever claimed the contact's first link get every later seat. Default (a).
4. **What a listed outsider can read in the browser, and for how long.** Example: Sam is archived after the show; until the organiser presses Remove, Sam's account can still read that one entry (Security, last row), though the board refuses Sam. (a) accept; the page marks the seat "ended — Remove to clear"; (b) change `firestore.rules` so calendarius happenings and days are readable by Space members only, not by a listed user (a rules change plus tests; listed users then read nothing directly). Default (a).
5. **The not-participating comment.** The day record is readable by every Space member, so "comment visible to organisers only" cannot hold there. (a) keep it, labelled "visible to members of this Space"; (b) drop the comment; (c) store it elsewhere (new storage). Default (a).

## Acceptance criteria

#### AC: add
**Requirements:** co-host-seat#req:add-cohost, co-host-seat#req:grant
(Every AC runs against in-memory fakes of the database and ports.) Owner/admin adds host or moderator to a dated planning, scheduled or live show; a Space member's contact gets the role at once with no seat; any other eligible contact is invited and its key gets a new `seat.id` and `seat.gen` = the contact's `bindingGeneration`. Refused, writing nothing: undated, cancelled, ended; a non-organiser; on the outsider branch, a target with any well-known Space role on either copy, inactive, briefless, split between two users, or bound to a user who has another brief or is a member; a 21st outsider contact.

#### AC: link-and-preview
**Requirements:** co-host-seat#req:cohost-preview, co-host-seat#req:invite-envelope, co-host-seat#req:invite-check
Copy link twice gives the same ID and PIN. Preview returns only title, date and granter name. A wrong PIN, a forged ID, a removed role, a cancelled or ended show all get the same "no longer valid". A frontend test finds no invite ID or PIN in local, session or IndexedDB storage or cookies after preview, sign-in and claim; "Enter code" claims with a typed PIN.

#### AC: dead-link
**Requirements:** co-host-seat#req:seat
With a frozen clock: grant, copy link, claim, Remove, re-grant the same contact and role in the same second; the old link (unclaimed, and claimed by its first user) gets "no longer valid"; the new link differs. A request carrying `seat` to any other writer is refused; `gen` without `id` or a malformed value fails `RelationshipRole.Validate`.

#### AC: claim
**Requirements:** co-host-seat#req:cohost-claim, co-host-seat#req:claim-transaction
Claim binds, lists and records `seat.gen` in one transaction; `space.userIDs`, the contactus module `userIDs`, contact roles and `users/{uid}` are unchanged. The same user repeats with success and no writes. Each refusal in the table, alone, writes nothing and leaves `acceptedCount` 0; in particular a wrong account opening a link whose contact is bound to Sam, and a Space member opening an unclaimed link, are refused and Sam then claims. A second user after a claim is refused. A planning show lands on "board opens when published".

#### AC: k1
**Requirements:** co-host-seat#req:k1-bind
K1 on an unbound legacy contact with neither epoch writes both epochs and a valid authority event. It writes no module `userIDs`, `space.userIDs`, `users/{uid}`, roles or status. Each of its refusals writes nothing.

#### AC: stale-listing
**Requirements:** co-host-seat#req:outsider-path, co-host-seat#req:contact-changes
A claimed outsider is made a member, then leaves through each of `remove_space_member` (then a manager rebuilds the brief), `update_contact` removing the last Space role, archive and reactivate: each time the board refuses them and replaying their link gets "no longer valid". A seat granted and never claimed (unbound contact, and an old contact with no epoch): the contact is made a member and leaves through each route, then the old link gets "no longer valid" and lists no one. A Space role added then removed suspends then revives the seat. Decision 3 re-add (contact owned by Sam): the new link lists Sam. A name edit keeps the seat. A rules test: a listed user reads the entry until Remove and not after.

#### AC: board
**Requirements:** co-host-seat#req:cohost-board
An outside host presents, finishes, sets submissions and ends; an outside moderator approves, rejects, hides and is refused presenting. Neither reaches another show, the plans route, publish, cancel or Space settings.

#### AC: remove
**Requirements:** co-host-seat#req:cohost-remove, co-host-seat#req:removal
Remove drops the keys, seats and listing in one write, including both users of a split binding; the next board call is refused; the link is dead; an archived co-host contact is removed the same way. A host may remove a moderator; a moderator may not remove anyone.

#### AC: access
**Requirements:** co-host-seat#req:member-path, co-host-seat#req:show-entry-userids
A member's roles are as today. Each of outsider-path (1)-(6) failing alone gives no role. A new show entry has empty `userIDs` and validates; a duplicate listed ID fails; another happening with empty `userIDs` still fails.

#### AC: d10
**Requirements:** co-host-seat#req:d10
An outsider moderator passes; a member moderator without contributor is refused, and still holds nothing after removing their own Space roles.

#### AC: other-writers
**Requirements:** co-host-seat#req:other-writers
`add_participants` refuses host/moderator for a non-member contact and any `seat`; `remove_participants` on a show entry removes the contact's users from `userIDs`; linkage routes refuse the show entry.

#### AC: lifecycle
**Requirements:** co-host-seat#req:lifecycle
RemoveShowDate and DeleteShow remove every seat and kill links; cancel and end keep the entry and kill links; publish and ChangeShowDate keep roles, seats and listing.

#### AC: per-date
**Requirements:** co-host-seat#req:per-date-model, co-host-seat#req:per-date-not-participating, co-host-seat#req:per-date-preserve
Roles on D follow the formula; a date-only host and a date-only moderator each set and clear their own `declined` and are restored; a non-organiser cannot write or remove `excluded`/`other` or remove another person's entry; 21 entries are refused; cancelling a slot keeps the three fields; the fields on the happening's own `adjustments` fail validation.

## Out of Scope

- A list of "shows I co-host" for an outsider (needs a query and an index): they reopen the invite link.
- Paying co-hosts, a co-host directory, recurring AskStage shows.
- Any change to the organiser routes or to member grants.

## Open Questions

- Whether AskStage sends the link by e-mail or the organiser copies it; this spec assumes copy.

---

*This document follows the https://specscore.md/feature-specification*
