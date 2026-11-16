---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Co-host seat — one show's board for a person outside the Space

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=request-change) |
**Status:** Draft
**Source Ideas:** —

This is a specification only; no co-host implementation or deployment is authorised by this draft. The owner statements below approve the product direction and the stated per-date fields. The exact changes labelled A1–A10 and the unanswered decisions below remain pending; a recommended default is not approval.

## Summary

An organiser adds a co-host (for example a freelancer hired from a job post) to one dated show: picks or creates a contact, picks host or moderator, copies a link. The co-host opens the link, signs in, and gets that show's board. They never join the Space. The role stays on the show's calendar entry keyed by contact; the person's user ID is listed on that entry's `userIDs`. The role key carries a seat: a random ID made at grant (the link is derived from it) and the contact's binding epoch, recorded at grant and re-recorded on every key of that contact on the entry when the claim binds the contact. Removing the role removes the seat, so the link is dead for ever; a later binding or status change, or actual membership departure, changes the epoch, so the seat is dead for ever, claimed or not. That includes a seat on another show granted before the person's first claim: the page shows it "link expired — re-add" (Decision 6). Entering the Contactus `excluded` role must also end a seat permanently, including for a never-member, but that requires the separately proposed and unapproved R3/A10 change below. While the contact holds a Space role the seat does not work; it works again only if the epoch did not change meanwhile. Product roles and `customer` never touch a seat (requires contactus PR 152 R1).

## Problem

Today host and moderator must be Space members (`calendarius` `show_role_grants.go:298`, identity rule `:162-193`). Owner decisions (2026-11-16, verbatim, not reopened):

- "We actually don't need to add user to space to give access. User can be added to specific records - check userIDs on happening record. We can add user on happening without adding to space. Same for one of a series - can add to happening adjustment."
- "I think roles  by contact is right way to do as this way you can assign roles to a not yet registered user and you can always lookup contact id by user id and vice versa"
- On relaxing "hosts and moderators must be members" to "a Space member, or a contact whose user is in this happening's userIDs": "All right and 1 approved. Yes, a user can be linked only to a single contact in a space."
- "1 - host on specific date is needed. I will have  weekly calls and need to assign different co-hosts for each day. Or have a permanent one for the recurring happening. We should have a way indicate a person assigned to recurring happening will not participate in a specific instance."
- On the day-record fields: "What I want is indication user was excluded or declined participate from the given event. I think we should have id and reason code and maybe a comment." Then "Approved" (`related`, `userIDs`, `notParticipating` on `days/{date}.happeningAdjustments.{happeningID}`, 20 each), and "Yes to related  if it is existing linkage".
- "We should distinguish invites with security code (like password) for joining and referral invites … The invite to join should be always acruoned on page opened from the link or user need to enter security code manually"; "if we have restrictions on model level that can be verified without loading other data they should be in Validate on DTO type"; "Don't overcomplicate stuff."

### Facts that shape the design

Contactus review baseline: PR 152 = `contactus-sync-user-roles`, head `a5f0bfbf628ff36d3b7e567c95e48f6cf217975e` (round 7, unmerged). R1/R2 are present on that branch but still require the A9 decision and a reviewed merge; R3 is absent and requires A10. Round-8 caller-binding validation is in progress and may add document reads, as noted below. Other repositories: origin/main at review time. File and line references are navigation aids; the eventual implementation must verify these contracts against the exact approved dependency revisions.

| # | Fact | Consequence |
|---|---|---|
| F1 | Every new happening copies the Space's `userIDs` (`happening_create.go:140`), the show entry too (`show_entries.go:105`); `HappeningDbo.Validate` requires a non-empty list and `WithUserIDs.Validate` refuses only empty and blank IDs, not duplicates (`sneat-go-core` `with_user_ids.go:16-26`). | Show entries stop copying; validation changes for them only; duplicate refusal is new. |
| F2 | PR 152 `contactRolesChange.endsMembership` uses the transition, not merely a roleless after-state: exclusion or `ex-member` after the write requests ending; otherwise the request must name a user-space role, and the contact must lose its last such role after a real role/listing existed, or a bound user brief must change from non-empty to empty. The prior-role test excludes `excluded` and `ex-member`; `customer` and product roles are not user-space roles. R1 therefore leaves a never-member's product-role/`customer` write alone; R2 lets a manager remove `ex-member` alone from an already-ended, unlisted contact without re-adding it when no non-empty user brief is being emptied. | Rebuilding a brief or reactivating a former member must not revive a seat: the stored epoch still has to match. These R1/R2 branch behaviours are dependency evidence, not owner approval or readiness to build. |
| F3 | Host wiring is sneat-go PR 1399, unmerged. The no-migration plan assumes no existing production AskStage show entries; the owner-approved read-only pre-deploy query must confirm this. This spec correction performs no production query. | No migration only if that check returns zero; otherwise stop and present the required migration for owner approval before deployment. |
| F4 | PR 152: archive, delete and status archived/deleted remove the brief for every contact of the cascade; `archive_contact` is `set_contacts_status archived` (item 2); `remove_space_member` removes the brief; giving a brief back (reactivate, `update_contact` rebuild) needs a membership manager (items 12-13); one brief per user (`refuseSecondUserBinding`, `user_binding.go:116-137`); a binding split between document and brief is read the safest way, `bindingOf`/`ownedBy`/`namesAnotherUser` (invariant 4); `ContactUserResolver` returns "" for an inactive, briefless, excluded or split contact (item 21). | Outsider checks read the binding the PR 152 way. |
| F5 | `RotateAuthorityGenerations` creates fresh random epochs. At the reviewed PR 152 head, contactus rotates on user, status or `member` changes and when the shared membership-ending path actually removes access/authority. Its recorded before-state does not include `excluded`: adding that role to a never-member with no access/authority to remove need not rotate anything. Contact-worker reads establish the before-state; authority events require both epochs. | Ordinary membership departure kills old seats, but permanent exclusion of a never-member is NOT established by this head. R3/A10 supplies that missing contract. K1 must use contactus's recorded before-state and existing epoch/event validation. |
| F6 | Only `create_contact` with `person.userID`, by a membership manager, binds a user without making them a member (`create_contact.go:138-151,334`); no route lets the user bind themselves so. The invite claim path appends the user to the contactus module `userIDs` (`claim_personal_invite.go:504-516`), and that list grants browser read of the whole contact roster (`firestore.rules:51-59,161-168`). | One new contactus operation (K1) that must never write that list. |
| F7 | CommittedMe mints spaceless MASS invites with a product-owned `targetType`, an HMAC-derived reserved ID, a 10-letter PIN, `Limit` 1, through `CreateMassInviteWithID` (`sneat-go` `committedme_cm_invites.go:32-53,133-143,392-411`). Public routes cannot reach them (`claim_personal_invite.go:766-771`, `get_personal_invite.go:87`, `join_info.go:32`, `create_mass_invite.go:105`); invites are not browser-readable (`firestore.rules:278-301`). | AskStage copies this. |
| F8 | `ClaimInvite` opens its own transaction around the unexported `claimInviteTx`, which takes an already-read invite (`claim_invite.go:59-130,165-169`); `validateClaimable` consumes the single use for the first user (`:142-163`). | Exporting the tx form lets the whole claim be one transaction: a refused claim consumes nothing. |
| F9 | A role key is `RelationshipRole{created{at,by}}` (`dbo4linkage/with_related.go:18-27`); `created.at` is RFC 3339 to the second (`show_role_grants.go:353`). | `created.at` cannot identify a grant: remove and re-add within one second repeat it (B1). |
| F10 | `authorize()` lets a moderator act only with the Space `contributor` role (D10, `facade.go:227-228`); the roles port returns only `[]string` (`facade.go:114`). Host-role changes are owner/admin only (`show_role_grants.go:213-232`). | The port must say "outsider". |
| F11 | AskStage reads only single, marked show entries (`show_entry_readers.go:120`); a planning show has no entry until dated (`dating.go:143-156`). `days/{date}` is readable by every Space member and its happening adjustment is deleted when its last slot goes (`calendar_day.go:24-26`, `happening_slot_adjust.go:57-59`, `adjustments.go:15`). | Per-date roles wait; cancel must keep the new fields. |
| F12 | Firestore refuses a read after a write in one transaction; `dalgo2memory.FirestoreProfile` does the same (`dalgo/adapters/dalgo2memory/database.go:36-44,140`). No contactus writer clears a contact's `userID`. | Every claim read happens in a read step; write steps take the records read. A binding is permanent (A3). |

## Behaviour (normative)

#### REQ: add-cohost

On the planned show page (owner/admin only, unchanged) "Add a co-host" offers "create a new contact" first, or picks an existing one, then picks host ("co-host") or moderator. Offered only when the show has a calendar entry and is planning, scheduled or live. A contact bound to a Space member gets the role at once (member path). Any other contact is shown "invited" with "Copy link". The actor of add, remove, list and Copy link is resolved by the member path only; an outside co-host is never an actor for them (calendarius `resolveIdentity`, `show_role_grants.go:163`). The page lists each co-host with Remove, in one of four states. Invited: no user of the contact is listed, the seat's `gen` equals the contact's epoch and the contact passes Add's rule (Copy link). Link expired — re-add: no user listed, and that fails ("Re-add" = Remove, then Add: a new link). Joined: a listed user passes outsider-path. Ended — Remove to clear: a listed user fails it. A member moderator without `contributor` is marked "needs contributor". For an unbound contact the page adds "links to other shows made before Sam joins expire when Sam joins one" (Decision 6). Example: the owner adds the new contact "Sam" as moderator of the dated "Monday Q&A"; the page shows "Sam — invited — Copy link".

#### REQ: cohost-preview

"Copy link" (a member actor who may change that role, for a non-member contact holding it) returns the same link every time for the same seat; it carries only an invite ID and PIN. Opening the link shows the show's title, date and the granter's display name, and nothing else; a wrong, unknown or dead link gets one answer, "This invitation is no longer valid". Signed out the action is "Sign in to help run this show"; signed in it is "Join as co-host". The invite ID and PIN are never written to browser storage (local, session, IndexedDB, cookies): sign-in keeps the link page open (in-page or popup), and a person who lost the page opens the link again or types the code into "Enter code".

#### REQ: cohost-claim

Joining binds the user to the contact, lists the user on the entry and records the seat's epoch, in one transaction, and writes nothing to the Space, its member list, the contactus module `userIDs` or the user record. A second person with the same link is refused; a refused claim consumes nothing, so the right person can still claim. The same person again succeeds and lands in the same place: the board for a published show, else "You are added; the board opens when the show is published — open this link again then".

#### REQ: cohost-board

The co-host uses the existing board and levels: host level presents, finishes, opens/closes submissions and ends (Decision 1); moderator level approves, rejects and hides. Nothing else in the Space is visible through AskStage: the organiser routes answer "show not found" (`plan.go:82-91`), their account lists no Space, and AskStage records are backend-only. Browser read of the entry: Decision 4.

#### REQ: cohost-remove

Remove drops the contact's host and moderator keys (their seats with them) and every user either copy of the contact names from the entry's `userIDs`, in one transaction. The next board call is refused; the link answers "no longer valid" for ever. The contact and its binding stay (a binding is permanent, A3). If a link reached the wrong person: Remove, archive that contact (the wrong person stays bound to the archived contact), add a new contact.

## Access rule (normative)

#### REQ: member-path

A Space member's roles are resolved exactly as today; the member path ignores any listing or seat.

#### REQ: outsider-path

A user holds the role their contact holds on a show entry as an outsider only when ALL hold: (1) the user is not in `space.userIDs`; (2) the user is in the entry's `userIDs`; (3) exactly one brief in `spaces/{s}/ext/contactus` is bound to the user, and both copies of that contact name only this user (PR 152 `ownedBy`); (4) the document exists and is active, and neither the brief nor the document holds a user-space role (F2: `excluded` and `ex-member` count; product roles and `customer` are ignored, and under R1 their writes add no `ex-member`); (5) the contact holds host or moderator on the entry; (6) that role key's `seat.gen` is set and equals the contact document's `bindingGeneration`. Anything else holds nothing. The roles port answers `{roles, outsider: true}`.

| Person | Can do |
|---|---|
| Listed outsider passing (1)-(6) | Their level on that one show, nothing else. |
| Outsider (seat claimed or not) later made a member, then leaving by any route | Member path while a member. Leaving rotates the epoch (F5), so (6) and the claim fail for good; a new seat needs Remove, Add and a new link. |
| Ex-member hired as co-host | Add refuses a contact holding `ex-member`. A manager first removes `ex-member` alone (R2), or archives that contact and creates a new one (one brief per user); then Add and a new link. |
| Outside host or moderator | Never an actor for add, remove, list or Copy link. |
| Never-member with no seat | Nothing. |

#### REQ: show-entry-userids

AskStage show entries are created with empty `userIDs`, which then holds only claimed outsiders. `HappeningDbo.Validate` allows an empty list for an entry carrying a managing-extension show marker, refuses blank IDs as today, and refuses duplicate IDs (new check, F1); every other happening is unchanged. Caps: at most 20 listed users, and at most 20 contacts holding host or moderator that are not the contact of a Space member.

#### REQ: d10

An outsider moderator passes the moderator level of that show without the contributor role (Decision 2). A member moderator still needs `contributor`. Only `outsider: true` from the port relaxes D10, and the port sets it only when the user is not in `space.userIDs`.

## Grant, link, claim, removal (normative)

#### REQ: seat

`RelationshipRole` gains one optional field `seat: {id, gen}` (A7). `id`: 32 lowercase hex characters from crypto/rand, written only by `AddCohost` when it creates the key. `gen`: the contact document's `bindingGeneration` (32 lowercase hex), written by `AddCohost` with `id` (absent only for an old unbound contact that has none), and rewritten by the claim whose K1 binds the contact, to the epoch K1 returns, on every key of that contact on this entry whose `gen` equals the epoch read before K1 (so host and moderator seats of one contact on one show both survive); never changed otherwise. Seats of that contact on other entries keep the old `gen` and die (Decision 6); the rule "`gen` equals the current epoch" never changes, so a member-then-leave rotation still kills every seat. The value is stored as is, not hashed: it is not a secret (members read it on the contact document) and no code may accept an epoch as proof of anything (A7). `RelationshipRole.Validate` checks both formats and refuses `gen` without `id`. Every writer other than `AddCohost` and the claim refuses a request that carries `seat`, and keeps an existing key's `seat` unchanged. Removing the key removes the seat; a new key always gets a new `id`.

#### REQ: grant

A new calendarius port operation `AddCohost(tx, ref, actor, contactID, role)` is the only path that gives host or moderator to a non-member. AskStage reads the show first and refuses unless it is planning (dated), scheduled or live. The operation resolves the actor by the member path only and applies the who-may table (F10: owner/admin for host; also the entry's member host for moderator). The target is either the member contact of a Space member (today's rule, no seat), or a contact that is active, has a brief, holds no user-space role on either copy, and is unbound, or owned (both copies) by a user who is not in `space.userIDs`, has no other brief, and whose contact has a `bindingGeneration`. It refuses when the 20-contact cap is full or the contact already holds that role. On an entry where the contact's user is already listed, the new key works at once (no link needed). It writes the key with `created` (`stampShowRoles`), a new `seat.id` and `seat.gen` = the target contact's `bindingGeneration` through `SaveHappeningUpdates` (relatedIDs rebuilt, version +1, `worker.go:154-162`). It never lists a user (Decision 3).

#### REQ: invite-envelope

The sneat-go AskStage adapter mints through `CreateMassInviteWithID` with ID = `"mi_"` + base64url(first 24 bytes of HMAC-SHA256(key, length-prefixed `askstage_cohost`, spaceID, showID, contactID, role, seat.id)). The envelope: `type: mass`, `channel: link`, `limit: 1`, no `spaceID`, `targetType: askstage_cohost`, `targetIDs: [spaceID, showID, contactID, role, seat.id]`, `from.userID` = `fromUserID` = the key's `created.by`, a 10-letter crypto/rand PIN, no expiry. A replay returns the stored envelope and PIN. Invitus gains the constant `askstage_cohost` (`IsProductOwnedTargetType`, `InviteDbo.Validate`) and an exported `ClaimInviteTx(ctx, tx, now, userID, invite, request)` that runs today's `claimInviteTx` on an invite the caller has read; nothing else changes in invitus.

#### REQ: invite-check

Preview and claim refuse revoked invites and refuse unless the invite's ID is the HMAC of its own `targetIDs`, its type is mass with `limit` 1, its PIN matches in constant time, the show is planning, scheduled or live, and the entry holds `role` for `contactID` with `seat.id` equal to `targetIDs[4]`. Preview additionally reads the contact document and current Space/contactus records in one read-only transaction. It requires the contact to exist, be active and briefed, neither copy to hold a user-space role, both binding copies to agree (or both be unbound), and the seat epoch to equal the contact epoch. An absent epoch matches only an absent epoch on an unbound legacy contact. A bound contact must have a valid `bindingGeneration`, exactly one matching brief, and a user who is not a Space member. These are seat-eligibility checks, independent of the preview visitor's identity; an already-claimed invite does not reveal a claimant. Every refusal is the same "no longer valid" answer.

#### REQ: claim-transaction

The claim is ONE AskStage transaction in two steps (F12). Read step, in this order: invite (invite port), show, entry (calendarius `ReadCohostEntryTx`), then space, contactus record and contact doc (K1 read step) — six base records. Contactus caller-binding integrity validation may additionally read each contact document whose brief names the claimant, including the target again; these required reads also finish in this step. Do not promise exactly six database reads. Read-step checks finish before the write step. Its first writer, `ClaimInviteTx`, checks its own refusal rules before mutating the invite. Write step: each writer takes the records the read step returned and reads nothing. A refused claim writes nothing and preserves the invite's pre-request claim state, including an earlier claimant and count.

| Refuses when (each: "no longer valid", nothing written) | Writes, in order |
|---|---|
| invite-check fails; invitus rules (`claimInviteTx`: revoked, used by another user); K1 read step refusals (user in `space.userIDs`, another brief bound to the user, either copy names another user, contact inactive, briefless or holding a user-space role, contact owned by the user with no `bindingGeneration`); the epoch K1 read not equal to `seat.gen` (absent equals only absent; any transition since the grant rotated it, F5); listing would exceed 20 | invitus `ClaimInviteTx` on the read invite: `acceptedByUserIDs`, `acceptedCount`. K1 write step (unbound contact only). calendarius `ListCohostUser` on the read entry: user into `userIDs`; when K1 bound the contact, `seat.gen` = K1's new epoch on the keys REQ seat names; via `SaveHappeningUpdates`. The same user already listed with `seat.gen` equal: no entry/contact/seat writes; a separate unclaimed invite is still consumed by `ClaimInviteTx`. |

#### REQ: k1-bind

contactus, in-process only (no route), two steps: `ReadContactBindingTx(ctx, tx, spaceID, contactID, userID) (*ContactBinding, error)` reads space, contactus record and contact through `ContactWorkerParams.GetRecords` (so the authority state before is recorded, F5), completes any additional caller-binding integrity reads required by that facade, runs every refusal below and exposes the epoch it read; `(*ContactBinding).BindTx(ctx, tx) (bindingGeneration string, err error)` reads nothing and returns the epoch after its write, from the record in memory. Its authority is the claim transaction's checks, since the claimant is not a Space member (PR 152 invariant 1 governs contacts bound to another user; K1 never touches one). It refuses a user in `space.userIDs`, a contact that is inactive, briefless, holds a user-space role on either copy, or whose either copy names another user, a contact owned by the user with no `bindingGeneration`, and a user who has another brief (`refuseSecondUserBinding`). Both binding copies must agree or both be unbound; a partially bound or split contact is refused rather than repaired by this claim. It writes only: the document's and the brief's `userID`, both epochs through contactus's update path (`applyContactUpdates`, so a legacy contact gets both, F5), and the authority event. It never writes `space.userIDs`, the contactus module `userIDs`, `users/{uid}`, roles or status. A contact already owned by the user: nothing written; it returns the current epoch.

#### REQ: removal

Calendarius `RemoveCohost(tx, ref, actor, contactID)` reads the entry, space, contactus record, actor's contact and target contact; resolves the actor by the member path only and applies the who-may table (a member host may remove a moderator); drops the contact's host and moderator keys and removes from `userIDs` every user either copy of the contact names (the document's `userID` survives archiving), through `SaveHappeningUpdates`. The invite is not touched: its `seat.id` no longer exists.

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

| Change (PR 152 with R1, R2; R3 still pending approval and implementation) | Effect on a seat |
|---|---|
| Archive, delete, status, `remove_space_member`, a member's last Space role removed, made a member, reactivated, re-bound | The epoch rotates (F5): (6), preview and claim fail for good, the seat claimed or not. |
| Transition into the Contactus role `excluded`, including a contact that has never been a member | Requires R3: rotate the binding epoch once on entry into exclusion, even without membership/listing/authority roles to remove. Removing exclusion never restores the old epoch. Repeating exclusion does not rotate again. This is not the reversible per-date `notParticipating` entry. Not implemented by the cited PR 152 head; the co-host build is blocked pending A10 and R3. |
| A user-space role added without `member` | (4) and the claim fail while any user-space role is held, `ex-member` included. When none is held again (the role removed, and `ex-member` removed alone by a manager if contactus recorded one, R2), the seat works again only if the epoch did not rotate meanwhile (removing an authority role such as `contributor` rotates it, F2); otherwise the page shows "link expired — re-add" or "ended". |
| Product-role, `customer`, name or other profile write | None (R1). |
| Another brief bound to the same user | Refused (`refuseSecondUserBinding`). |
| A plain member archives an unbound invited contact | Possible (PR 152 gates bound contacts only); the pending seat dies. Denial only. |

Browser read lasts longer than the seat: Firestore's `isUserListedOnDoc()` looks only at the entry's `userIDs`, so a listed user can read that one entry until Remove, RemoveShowDate or DeleteShow, whatever the contact's state. The page shows such a seat as "ended — Remove to clear" (Decision 4).

## One date of a recurring happening (normative, later slice)

#### REQ: per-date-model

For date D: roles(D) = (series roles plus `related(D)`) minus every role of a contact in `notParticipating(D)` (A8: not-participating wins, so a date-only co-host can decline). An outsider holds a role on D only if listed on the happening's `userIDs` or on `userIDs(D)`, passes outsider-path (1), (3)-(4) and (6), and holds the role on D. Who may write `related(D)`: the who-may table evaluated on D. The writer of `userIDs(D)` (date-only claim) is specified with step 8. Removing someone from the series leaves their per-date entries, each shown on its date.

#### REQ: per-date-not-participating

`notParticipating(D)` maps contact ID to `{reason: declined|excluded|other, comment ≤200, by, at}`; it only removes; removing the entry restores the person, a `related(D)` grant included. `excluded` and `other`: written and removed only by the Space's owner/admin. `declined`: by the contact's bound user for themselves, only while they hold a role on D with `notParticipating(D)` ignored for their own contact (member path, or outsider conditions for D), or by owner/admin; a self-recorded `declined` may be removed by that user under the same condition or by owner/admin, any other entry only by owner/admin. Validate (DTO): reason in the list, comment length, `by`/`at` present, 20 entries.

#### REQ: per-date-preserve

`HappeningAdjustment.IsEmpty()` is false while `related`, `userIDs` or `notParticipating` is non-empty, so cancelling or revoking a slot adjustment deletes only the slot. `HappeningDbo.Validate` refuses the three fields on the happening's own `adjustments`.

## Stored data

| Record | Field | Status | Read / written by |
|---|---|---|---|
| `spaces/{s}/ext/calendarius/happenings/{showID}` | `userIDs` | EXISTING field; NEEDS APPROVAL A1 (show entries: starts empty, means "claimed outsiders") | R access, claim, removal; W claim, removal |
| same | `related.contactus.contacts.{c}.rolesOfItem.host\|moderator` | EXISTING; NEEDS APPROVAL A2 (may name a non-member contact) | R access, link, preview, claim; W grant, removal |
| same | `….rolesOfItem.{role}.seat` `{id, gen}` | NEEDS APPROVAL A7 (new optional field on the shared role-key type; `gen` written at grant and, on every key of the contact on the entry, at the binding claim; the raw epoch, readable by every listed co-host) | R access, preview, claim; W grant (`id`, `gen`), claim (`gen`) |
| same | `relatedIDs`, `version` | EXISTING | W on every role or listing write |
| `spaces/{s}/ext/contactus` | `contacts.{c}.userID` | EXISTING; NEEDS APPROVAL A3 (bound contact with no user-space role, `customer` allowed; approved in principle 2026-11-16 for video-room callers; the binding is permanent and Space-wide, Security) | R identity, preview; W claim (K1) |
| `spaces/{s}/ext/contactus` | `userIDs` | EXISTING, never written here | — |
| `spaces/{s}/ext/contactus/contacts/{c}` | `userID`, `membershipGeneration`, `bindingGeneration` | EXISTING (A3) | R identity, seat, preview; W claim (K1) |
| contact document and brief | `roles` (`ex-member`) | EXISTING; NEEDS APPROVAL A9 (PR 152 R1, R2: `ex-member` only on a real membership end; a manager may remove it alone) | R access, grant, preview, claim; W contactus only |
| contact document | existing `bindingGeneration` on transition into `excluded` | NEEDS APPROVAL A10 (R3: meaning change for never-members; no new field) | R access, preview, claim; W contactus only |
| `spaces/{s}/ext/contactus/authorityEvents/{id}` | record | EXISTING | W claim (K1) |
| `ext/invitus/invites/{id}` | mass invite, `targetType: askstage_cohost` | EXISTING record; NEEDS APPROVAL A4 (new invite kind) | R preview, claim; W link (first), claim |
| `spaces/{s}/ext/askstage/shows/{showID}` | `state`, `title` | EXISTING | R grant, preview, claim, removal |
| `spaces/{s}`, `users/{uid}` | — | never written here (`space.userIDs` read) | R access, grant, claim; preview (`spaces/{s}` only) |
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

| Action | Base document reads (shared-facade integrity reads may add to these) | Writes |
|---|---|---|
| Add (grant) | 6: show, entry, space, contactus, actor contact, target contact | 1 entry |
| Copy link | 3: show, entry, invite (plus today's organiser check) | 1 invite (first time only) |
| Preview | 6 in one read-only transaction: invite, show, entry, Space, contactus (eligibility and granter's name), contact document (current epoch/status/binding) | 0 |
| List (page) | 4: show, entry, space, contactus, plus 1 contact doc per non-member co-host contact (≤20) | 0 |
| Claim (one transaction) | 6 base records plus contactus caller-binding integrity reads; all before writes | 5: invite, contact doc, contactus, authority event, entry (same-invite repeat: 0; first claim of a separate invite for an already-current seat: 1 invite) |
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
| Link forwarded, or opened by a wrong or ineligible account | `limit` 1; an ineligible claim is refused inside the one transaction and consumes nothing. A claimed link binds whoever claimed it to that contact permanently and Space-wide (no writer clears `userID`, F12): (i) every contact-keyed check follows them, for example confirming a financial agreement addressed to the contact (calendarius `financial_agreement_confirmation.go:213-229` via `ContactUserResolver`); (ii) they cannot later join the Space through an invite to, or a self-join creating, another contact (sneat-core-modules `claim_personal_invite.go:286-292`, contactus `create_contact.go:151`, `ensure_space_member.go:168`), and a second-contact claim gets only "no longer valid". Hence Add offers "create a new contact" first; repair: Remove, archive, new contact. |
| Outside co-host manages co-hosts | Actor of add, remove, list and Copy link resolved by the member path only. |
| Claim leaks the contact roster | K1 never writes the module `userIDs` (F6). |
| Binding a user to an owner/admin contact | Grant, claim and K1 require a contact with no user-space role. |
| Outsider seat made outside AskStage | Only `AddCohost` creates a seat; other writers refuse `seat`; `add_participants` stays member-only. |
| Invite code left in the browser | Never stored (cohost-preview). |
| Outsider reads the Space | Not listed on `spaces/{s}` or the contactus module, no `users/{uid}` brief, AskStage records backend-only. Readable: the one entry, only by knowing its Space and show IDs (no collection-group index on `happenings.userIDs`), until Remove: title, schedule, `createdBy`, contact IDs, granter UIDs, seats and other co-hosts' UIDs (Decision 4). |

## Build split

Prerequisites: sneat-go PR 1399 (`askstage-wiring`); contactus PR 152 (`contactus-sync-user-roles`) merged WITH R1/R2, a named dependency (A9, a change of what `ex-member` means): **R1** an ordinary roles write ends real membership on a transition, using the before-state roles/listing or a bound user brief losing its roles, not merely a roleless after-state; `excluded` and `ex-member` alone do not count as prior membership; a never-member bound contact is untouched by product-role or `customer` writes (no `ex-member`, no rotation). **R2** a membership manager may remove `ex-member` alone from an already-ended, unlisted contact, and it stays removed when no non-empty user brief is being emptied. **R3** (separate pending approval A10): entering the Contactus role `excluded` rotates the contact binding epoch even for a never-member with no listing or user brief; removing exclusion cannot restore a prior seat. The cited PR 152 does not provide R3; do not implement or wire co-host access until the separately approved change passes its real-facade tests. After the listed owner approvals and independently reviewed dependency changes, each step is intended to land safely alone; steps 1-6 are the first usable slice (a hired co-host runs one single text show).

| Step | Repo | Content | Needs |
|---|---|---|---|
| 1 | sneat-core-modules | `RelationshipRole.seat` + Validate; invitus `askstage_cohost` and `ClaimInviteTx` | A4, A7 |
| 2 | calendarius | show-entry-userids, outsider-path + port `outsider`, AddCohost, `ReadCohostEntryTx`, ListCohostUser, RemoveCohost (member-path actor), `seat` refusal in other writers, `remove_participants` cleanup, co-host list reader with the four states | step 1, A1, A2 |
| 3 | contactus | K1 `ReadContactBindingTx` + `BindTx` | PR 152 merged with R1, R2; separately approved R3; A3, A10 |
| 4 | askstage backend | ports, routes (add, list, link, remove, preview, claim), D10 with `outsider`, against fakes except AC stale-listing (real contactus facade on the in-memory database); invite-check calls the invite port's ID check (no key in AskStage) | 1-3 for wiring only |
| 5 | sneat-go | wire ports; the invite adapter mints and checks the ID (HMAC) with the key injected from the host secret, as CommittedMe's adapter does; AC wiring | PR 1399, A6, steps 1-4 |
| 6 | askstage frontend | add step, list with states, Copy link, preview, Enter code, claim landing | step 5 deployed |
| 7 | calendarius | per-date fields, rules and preserve | A5, A8 |
| 8 | askstage | per-date co-host screens, `userIDs(D)` writer | recurring AskStage shows (not planned) |

## Decisions for the owner

All six decisions below are unanswered proposals in this draft. Their defaults describe the proposed behaviour and acceptance criteria, not approval. In particular, Decision 6's cross-show expiry policy and A10's exclusion-triggered epoch change must be decided before implementation. The already approved per-date fields do not approve changing comment visibility (A5) or exclusion precedence (A8).

1. **May an outside co-host end the show?** Host level can end. Options: (a) yes, host level unchanged; (b) end stays with organisers and member hosts; (c) offer outsiders moderator only. (a) is no new code but lets a hired stranger end the show. Default (a).
2. **D10 for an outside moderator.** D10 needs the contributor role, which an outsider cannot have. (a) outsider moderator passes for that one show; (b) outsiders may only be hosts. Default (a).
3. **Re-adding a person who joined an earlier show.** Example: Sam co-hosted last week; the organiser adds Sam's contact to this week's show. (a) a new link each time; (b) Sam is listed at once. (b) saves one click but lets whoever claimed the contact's first link get every later seat. Default (a).
4. **What a listed outsider can read in the browser, and for how long.** Example: Sam is archived after the show; until the organiser presses Remove, Sam's account can still read that one entry (Security, last row), though the board refuses Sam. (a) accept; the page marks the seat "ended — Remove to clear"; (b) change `firestore.rules` so calendarius happenings and days are readable by Space members only, not by a listed user (a rules change plus tests; listed users then read nothing directly). Default (a).
5. **The not-participating comment.** The day record is readable by every Space member, so "comment visible to organisers only" cannot hold there. (a) keep it, labelled "visible to members of this Space"; (b) drop the comment; (c) store it elsewhere (new storage). Default (a).
6. **Several seats granted before the person's first claim.** Example: Sam is new; the owner adds Sam to four Mondays, sends four links; Sam opens Monday 1. Joining binds Sam's contact, which changes its epoch. (a) Monday 1's host and moderator seats are kept, the other Mondays show "link expired — re-add" (one Re-add each; after the first join every new seat works); (b) refuse a second seat for an unbound contact that has an unclaimed one (needs a query over every show, and blocks the weekly case); (c) accept unclaimed seats on a "bound by AskStage" marker on the contact (new stored field). Default (a): no query, no new field, and the rule "seat epoch equals the current epoch" is unchanged, so the member-then-leave case stays closed.

## Acceptance criteria

#### AC: add
**Requirements:** co-host-seat#req:add-cohost, co-host-seat#req:grant
(ACs run against in-memory fakes of the database and ports, except AC stale-listing and AC wiring.) Owner/admin adds host or moderator to a dated planning, scheduled or live show, and a member host adds a moderator; a Space member's contact gets the role at once with no seat; any other eligible contact is invited and its key gets a new `seat.id` and `seat.gen` = the contact's `bindingGeneration`; a `customer` contact is eligible. Refused, writing nothing: undated, cancelled, ended; a non-organiser; the contact already holds that role; on the outsider branch, a target with any user-space role on either copy, inactive, briefless, split between two users, bound with no `bindingGeneration`, or bound to a user who has another brief or is a member; a 21st outsider contact.

#### AC: link-and-preview
**Requirements:** co-host-seat#req:cohost-preview, co-host-seat#req:invite-envelope, co-host-seat#req:invite-check
Copy link twice gives the same ID and PIN; the stored invite has `type: mass`, `limit` 1, no `spaceID`, `targetType: askstage_cohost`, the five `targetIDs`, and `from.userID` = `fromUserID` = the key's `created.by`. The generic personal claim and join_info refuse it. Preview returns only title, date and granter name. A wrong PIN, a forged ID, a revoked invite, a removed role, a cancelled or ended show, a missing/inactive, partially bound or split-bound contact, a bound contact with no valid epoch, and an epoch mismatch all get the same "no longer valid". For signed-out and signed-in preview, test first binding on another show, archive/reactivate, exclusion/removal and membership departure: no title, date or granter name is returned from a dead seat. A frontend test finds no invite ID or PIN in local, session or IndexedDB storage or cookies after preview, sign-in and claim; "Enter code" claims with a typed PIN.

#### AC: dead-link
**Requirements:** co-host-seat#req:seat
With a frozen clock: grant, copy link, claim, Remove, re-grant the same contact and role in the same second; the old link (unclaimed, and claimed by its first user) gets "no longer valid"; the new link differs. A request carrying `seat` to any other writer is refused; `gen` without `id` or a malformed value fails `RelationshipRole.Validate`.

#### AC: claim
**Requirements:** co-host-seat#req:cohost-claim, co-host-seat#req:claim-transaction
Claim binds, lists and records `seat.gen` in one transaction; `space.userIDs`, the contactus module `userIDs`, contact roles and `users/{uid}` are unchanged. The same user repeats the same invite with success and no writes. Each refusal in the table, alone, preserves every pre-request record: an unclaimed invite keeps `acceptedCount` 0, and an already-claimed invite keeps count 1 and its original claimant; in particular a wrong account opening a link whose contact is bound to Sam, and a Space member opening an unclaimed link, are refused and Sam then claims. A second user after a claim is refused. The claim that would list a 21st user is refused. A planning show lands on "board opens when published".

#### AC: two-seats
**Requirements:** co-host-seat#req:seat, co-host-seat#req:add-cohost
Two seats granted before the first claim, on an unbound contact. Host and moderator on one show: after the host link is claimed both roles work and the moderator link lands on the board without entry/contact/seat writes; its separate invite is consumed, with `acceptedCount` changing from 0 to 1 and Sam recorded in `acceptedByUserIDs`. Repeating that moderator link writes nothing. Seats on shows A and B: after A is claimed, B's page shows "link expired — re-add" and B's link gets "no longer valid"; Re-add gives a new link that Sam claims with no epoch change, and A still works.

#### AC: wiring
**Requirements:** co-host-seat#req:claim-transaction, co-host-seat#req:k1-bind
In sneat-go, the wired claim (real invitus, calendarius, contactus and AskStage) runs end to end on `dalgo2memory` with `FirestoreProfile` (refuses a read after a write) for a first claim, a repeat, and each refusal in the claim table; each refusal leaves every record unchanged.

#### AC: k1
**Requirements:** co-host-seat#req:k1-bind
K1 on an unbound legacy contact with neither epoch writes both epochs and a valid authority event. It writes no module `userIDs`, `space.userIDs`, `users/{uid}`, roles or status. Each refusal is returned by the read step and writes nothing; `BindTx` makes no read (a database that counts reads sees none). Include an already-bound claimant so contactus's extra integrity reads are exercised and finish before the first write; the test must not rely on an exact six-read total.

#### AC: stale-listing
**Requirements:** co-host-seat#req:outsider-path, co-host-seat#req:contact-changes
Runs against the real contactus facade (PR 152 with R1, R2 and separately approved R3) on the in-memory database, not a fake. A claimed outsider is made a member, then leaves through each of `remove_space_member` (then a manager rebuilds the brief), `update_contact` removing the last Space role, archive and reactivate: each time the board refuses them and replaying their link gets "no longer valid". A seat granted and never claimed (unbound contact, and an old contact with no epoch): the contact is made a member and leaves through each route, then the old link gets "no longer valid" and lists no one. For a claimed never-member with no Space/module listing or user brief, add `excluded`, remove it, and assert the original epoch never returns: board, preview and claim refuse the old seat throughout and after removal; repeat exclusion is a no-op. Repeat for a never-claimed seat. On a claimed seat: a product role, then `customer`, added and removed leave the seat working, no `ex-member`, the epoch unchanged; `spectator` added suspends it, and after it and any `ex-member` (by a manager) are removed the seat works if and only if the epoch is unchanged. Decision 3 re-add (contact owned by Sam): the new link lists Sam. A name edit keeps the seat. A rules test: a listed user reads the entry until Remove and not after.

#### AC: board
**Requirements:** co-host-seat#req:cohost-board
An outside host presents, finishes, sets submissions and ends; an outside moderator approves, rejects, hides and is refused presenting. Neither reaches another show, the plans route, publish, cancel or Space settings, and both are refused add, remove, list and Copy link.

#### AC: remove
**Requirements:** co-host-seat#req:cohost-remove, co-host-seat#req:removal
Remove drops the keys, seats and listing in one write, including both users of a split binding; the next board call is refused; the link is dead; an archived co-host contact is removed the same way. A member host may remove a moderator; a member moderator may not remove anyone. Repair: after Remove and archive, a new contact for the right person gets a new link that they claim; the wrong person's link and account get nothing.

#### AC: access
**Requirements:** co-host-seat#req:member-path, co-host-seat#req:show-entry-userids
A member's roles are as today. Each of outsider-path (1)-(6) failing alone gives no role. A new show entry has empty `userIDs` and validates; a duplicate listed ID fails; another happening with empty `userIDs` still fails.

#### AC: d10
**Requirements:** co-host-seat#req:d10
An outsider moderator passes; a member moderator without contributor is refused, and still holds nothing after removing their own Space roles.

#### AC: other-writers
**Requirements:** co-host-seat#req:other-writers
`add_participants` refuses host/moderator for a non-member contact and any `seat`, and leaves an existing key's `seat` unchanged when it adds another contact; `remove_participants` on a show entry removes the contact's users from `userIDs`; linkage routes refuse the show entry.

#### AC: lifecycle
**Requirements:** co-host-seat#req:lifecycle
RemoveShowDate and DeleteShow remove every seat and kill links; cancel and end keep the entry and kill links; publish and ChangeShowDate keep roles, seats and listing.

#### AC: per-date
**Requirements:** co-host-seat#req:per-date-model, co-host-seat#req:per-date-not-participating, co-host-seat#req:per-date-preserve
Roles on D follow the formula; a date-only host and a date-only moderator each set and clear their own `declined` and are restored; an ended co-host (removed, or failing (1), (3)-(4) or (6)) cannot write or remove `declined`; a non-organiser cannot write or remove `excluded`/`other` or remove another person's entry; 21 entries are refused; cancelling a slot keeps the three fields; the fields on the happening's own `adjustments` fail validation.

## Out of Scope

- A list of "shows I co-host" for an outsider (needs a query and an index): they reopen the invite link.
- Paying co-hosts, a co-host directory, recurring AskStage shows.
- Any change to the organiser routes or to member grants.

## Open Questions

- Whether AskStage sends the link by e-mail or the organiser copies it; this spec assumes copy.

---

*This document follows the https://specscore.md/feature-specification*
