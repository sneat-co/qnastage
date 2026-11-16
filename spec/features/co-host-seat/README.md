---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Co-host seat — one show's board for a person outside the Space

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

A co-host — for example a freelancer hired through a job post — gets the question board of one show without becoming a member of the Space. The organiser adds a co-host from the planned show page, picks or creates a contact, chooses a role, and gets a single-use link to send. The co-host opens the link, sees the show and who invited them, signs in, and lands on that show's host board.

The co-host is granted through a product-owned, gated invite. The invite never grants Space membership. Access is a role keyed by contact plus an explicit listing: for the whole show, in the happening's `userIDs`; for one date of a recurring happening, in that date's `happeningAdjustments.{happeningID}.userIDs`. A co-host listed for one date only holds a role for that date only. A `notParticipating` entry on a date removes a person from that date only.

## Problem

Today only a member of the Space can hold the host or moderator role of a show. The role is stored on the happening keyed by contact, and the identity rule that resolves a user to that contact requires the user to be in the Space's `userIDs` with exactly one active-member contact. A freelancer hired for one show would have to join the Space, which gives them the whole Space subtree — far more than one show's board.

Owner decisions, written here as decided and not reopened:

- (2026-11-16) "We actually don't need to add user to space to give access. User can be added to specific records - check userIDs on happening record. We can add user on happening without adding to space. Same for one of a series - can add to happening adjustment."
- (2026-11-16) "roles by contact is right way to do as this way you can assign roles to a not yet registered user and you can always lookup contact id by user id and vice versa." No per-user roles map.
- (2026-11-16) The earlier rule "hosts and moderators must be members of the Space" is relaxed: a host or moderator role may be held by a Space member, OR by a contact whose bound user is listed in that happening's `userIDs`.
- (2026-11-16) "a user can be linked only to a single contact in a space."
- (2026-11-16) "host on specific date is needed. I will have weekly calls and need to assign different co-hosts for each day. Or have a permanent one for the recurring happening. We should have a way indicate a person assigned to recurring happening will not participate in a specific instance."
- (2026-11-16) STORAGE APPROVED ("Approved"): three optional fields on the day record's happening adjustment, `spaces/{space}/ext/calendarius/days/{date}` → `happeningAdjustments.{happeningID}`: `related` (same shape as the roles on the happening, contact-keyed `rolesOfItem`), `userIDs` (outsiders who get access on that date only), and `notParticipating` (a map keyed by contact ID → `{ reason: "declined" | "excluded" | "other" (required), comment (optional, at most 200 characters), by (the user who recorded it), at (time) }`). The owner rejected the name "absent" because it "may imply user did not show up"; he wants "indication user was excluded or declined participate from the given event … id and reason code and maybe a comment". It only removes a role for that date, never grants; removing the entry restores the person; `declined` may be recorded by the person themselves or by an organiser; the comment is visible to organisers only. Each of the three is capped at 20 entries per date.
- (2026-11-16) Rule: roles on date D = the series roles, minus `notParticipating`, plus that date's `related`. An outsider has access on date D if listed in the happening's `userIDs` or in that date's `userIDs`, AND holds a role by that rule.

Facts read in the code on 2026-11-16 (origin/main of each repository, except AskStage which is this worktree). Two facts differ from the brief and are called out inline:

- The happening record embeds `userIDs` (`dbmodels.WithUserIDs`, `backend/dbo4calendarius/happening_dbo.go:26`), but today it is a snapshot of the Space's `userIDs` taken at creation. `initNewHappening` copies it (`happening_create.go:140`, called by `ShowEntries.CreateShowEntry` at `show_entries.go:105`); four other writers copy it directly: `event_happenings.go:86`, `recurring_schedule.go:135`, `responsibilities.go:96`, `source_linked_date_tasks.go:222`. The show-role identity rule does not read it — it reads the Space's `userIDs` (`show_role_grants.go:163`). So "userIDs on happening record" exists as a field but is not an access list yet.
- The day adjustment record does NOT carry these fields. `HappeningAdjustment` is only `Slots` (`adjustments.go:11-12`) and `SlotAdjustment` is only `Adjustment`, `Cancellation` and `RequestIDs` (`adjustments.go:32-37`); the grant rule says show roles go on the whole entry only, never a slot or day adjustment (`show_role_grants.go:29`, `:381-384`). The approved fields are new (Stored data).

### The existing access checks (verified)

- AskStage `authorize()` (`backend/facade4askstage/facade.go:203-232`): owner/admin pass everything; a participant `host` role passes every staff level (`:220-226`); a participant `moderator` role passes only the moderator level and only when the user is also a Space `contributor` (D10, `:227-230`). `ParticipantRoles` returns only `([]string, error)`, so today `authorize()` cannot tell a member from a non-member.
- Staff levels: moderator = approve, reject, hide (`moderate.go:106-111`, `:189-191`, `:317-318`); host = present, finish, set submissions, end (`host.go:19-35`, `end.go:33-39`); organiser = create, edit, delete, plan, publish, date, cancel (owner/admin only, `plan.go:80-92`).
- The staff board and staff commands are reached by code only; no route, body or answer carries a Space or show ID (`api.go:33`, `bycode.go:19-27`).
- Roles are keyed by contact on the happening's `related.contactus.contacts.{id}.rolesOfItem` map (`participant_role.go:72`, `:197-198`).
- Who may grant or remove a role (`show_role_grants.go:213-232`): host only by the Space's owner/admin; moderator by owner/admin or the entry's host. A grant of host or moderator must name a contact bound to a member (`:298`); removal never needs that.
- The identity rule (`show_role_grants.go:162-193`): the Space lists the user in `userIDs`; the contactus Space record has exactly one contact brief bound to the user holding `member` and not `excluded`/`ex-member`; that contact's document exists, is active, holds `member` and is not `excluded`/`ex-member`. Zero or more than one bound contact gives no authority (fail closed).
- `ShowEntryRoles` reads the entry, then the Space record, then resolves the user by the same identity rule, and returns the roles of the one resolved contact (`show_entry_readers.go:41-62`).

## Part 1 — Behaviour (normative)

The journey, with the screens named. Screens are named in plain words; the frontend is not built yet, so exact component names are a build detail. Every screen's entry and exit are stated.

#### REQ: add-cohost-screen

The organiser's planned show page gets an "Add a co-host" action. Entry: the planned show page (owner/admin only, unchanged). The action opens a small step that (a) picks an existing contact or creates one (name, email or phone), then (b) chooses the role (host-level "co-host" or "moderator"), then (c) produces a link to send, or — when the contact is already bound to a user — adds that user at once with no link. Exit: back to the planned show page, which lists the co-host with a state (invited or joined) and a Remove action. The action is offered only for a show with a date (a calendar entry exists) and not cancelled, ended or deleted.

Example: an owner opens the planned show page for "Monday Q&A" (already dated), taps "Add a co-host", picks the unbound contact "Sam", chooses co-host, and gets a link; the page shows "Sam — invited".

#### REQ: cohost-invite-link

The link is a single-use, gated, product-owned invite. It names the target contact and the show, and carries its own proof (ID and PIN). Opening it signed out shows a preview: the show's title, date, and the name of who invited them — and nothing else. It never carries a Space ID or show ID in the URL or in what the preview shows. Entry: the link. Exit: the preview's only action is to sign in or register (or, when already signed in, to claim); after that the same link is claimed.

Example: Sam opens the link on a phone with no account, sees "Monday Q&A — Monday 19:00 — invited by the organiser", and a "Sign in to help run this show" button.

#### REQ: cohost-claim

Claiming the link after sign-in binds the signed-in user to the target contact, adds the user to the happening's `userIDs` (or to that date's `userIDs`), and grants the contact's already-stored role. It does NOT add the user to `space.userIDs`, writes no Space member role on the contact, and writes no member Space brief on the user record. The claim is single-use: a second sign-in with the same link is refused; a retry by the same user answers success (idempotent). Entry: the preview's sign-in, or the explicit claim action for an already signed-in user. Exit: the show's host board when the show is published; a "you are added, the show is not published yet" confirmation when it is still planning.

Example: Sam signs in and is taken straight to Monday Q&A's host board; the Space's member list does not gain Sam, and Sam's account has no new Space in its switcher.

#### REQ: cohost-board

The co-host sees exactly what their role allows on the show's host board, using the existing route levels and the existing by-code entry. Entry: the claim, or later the board's code. Exit: the show's end state (the board still answers after End, when hiding still works) or removal.

Example: a co-host at host level sees the waiting queue, the controls, and the host actions; a moderator sees the queue and the approve/reject/hide actions only.

#### REQ: cohost-role-levels

What the co-host can do on the board is the existing staff level, nothing more and nothing less: host level (the product calls this "co-host") can present questions, mark answered, open/close submissions and end the show; moderator level can approve, reject and hide only. Whether an outside co-host may end the show is Decision 1.

Example: a moderator taps "present question" and gets forbidden; a co-host (host level) taps it and the question goes on air.

#### REQ: cohost-cannot-see

The co-host can see only their one show's board, and cannot see or act on anything else in the Space: no other shows, no member or contact list, no planning or publish screens, no cancel, no payments, no Space settings. The organiser routes stay owner/admin only.

Example: the co-host's account lists no AskStage Space; a direct call to the plans route for the Space answers "show not found", the same answer a stranger gets.

#### REQ: cohost-state-and-remove

The organiser's planned show page shows each co-host with a state — invited (link not yet claimed) or joined (claimed, or already bound at grant) — and a Remove action. Remove revokes the seat and any pending invite in one transaction. Entry: the planned show page. Exit: the same page, with the co-host gone and their board access gone at once.

Example: the organiser removes Sam; Sam's next board read is refused, the show's `userIDs` no longer lists Sam, and Sam's unclaimed link now says "invite revoked".

## Part 2 — The exact access rule (normative)

**Problem → Rule (listing).** Today a new happening's `userIDs` is a copy of every Space user. As an access list that is unsafe: ex-members stay listed; a listed user can read the document and so every listed member's ID from the browser; the cap cannot work. The simplest safe rule is to stop snapshotting: `happening.userIDs` holds only users an organiser explicitly listed as non-member co-hosts. The listing alone never grants anything. A member's authority never comes from the listing. A non-member counts only if listed AND holding host/moderator through their single bound contact AND not a current member. The cap counts only listed users who are not in the Space's `userIDs`.

#### REQ: access-member-path

The member path is unchanged: a user who is a member of the Space, whose exactly one active-member contact holds the role on the happening, keeps the role as today. The identity rule, the grant rule and `ShowEntryRoles` read exactly what they read today for this path. A member is never added to the happening's `userIDs`.

Example: a Space member who is already a moderator of a show keeps moderating after this feature lands, with no migration.

#### REQ: access-nonmember-path

A user counts as host or moderator of a show when, and only when: the user is NOT in the Space's `userIDs`; the user is listed in the happening's `userIDs`; exactly one contact in the Space is bound to the user; that contact is active and not `excluded`/`ex-member`; and that contact holds the role on the happening. The user need not hold a Space role.

Example: a freelancer whose one active contact holds `host` on Monday Q&A, whose user ID is in Monday Q&A's `userIDs` and not in the Space's `userIDs`, passes the host check for that show and for no other show.

#### REQ: access-fail-closed

Zero bound contacts, or more than one, gives no role. An inactive, excluded or ex-member contact gives no role. A user listed in the happening's `userIDs` but bound to no active contact, or to two, holds nothing. A user in the Space's `userIDs` never takes authority from the listing.

Example: an excluded former member still in a legacy snapshot `userIDs` reads as no role — they are not resolved to an active contact, and they are not a member either.

#### REQ: access-listing-rule

`happening.userIDs` is the explicit non-member co-host list and nothing else. New show entries are created with an empty list; the five snapshot sites are removed. Existing show entries are migrated once: their `userIDs` is cleared, because every entry today is a pure snapshot and no legitimate listing exists yet; from then on the list holds only explicitly granted non-member co-hosts. The cap counts only listed users who are not in the Space's `userIDs`, plus unbound contacts that hold host or moderator (pending invites), at most 20 in all (see `REQ: cohost-cap`).

Example: a show whose happening lists 20 non-member co-hosts refuses a 21st with a list-full answer and writes nothing; a Space member on the show holds the role without being listed and is never counted.

#### REQ: access-d10

The D10 rule "a moderator must also be a contributor of the Space" stays for a member. For a non-member who passes the non-member path, that path satisfies D10 for that one show only (Decision 2): they are a moderator of that show and nothing else. A member moderator who is not a contributor is refused; when such a member later leaves the Space they are not listed in the happening's `userIDs` (members are never listed), so they do not gain moderation.

Example: a hired moderator who is not a Space contributor approves a question on their one show; the same person cannot moderate any other show, and a member moderator without the contributor role cannot upgrade themselves by leaving.

#### REQ: access-check-in-transaction

Every check that decides a write — who may grant, who may remove, and the claim's binding — runs inside the transaction that makes the write, reading the happening, the Space, the contactus record and the contact document before any write. A role removed between two attempts is re-checked on the retry.

Example: a co-host demoted between two attempts of a write is refused on the retry before anything is written.

## Part 3 — The invite (normative)

**Problem → Rule (invite).** The generic personal-invite claim route (`/v0/invites/accept_personal_invite`) adds the claimant to the Space, and the public join-info route (`/v0/space/join_info`) returns the `spaceID` and the target contact's brief to anyone holding `(inviteID, pin)`. The co-host invite must be impossible to claim through any route that grants Space membership, and the public join-info route must not reveal more than the show's title, date and the inviter's display name. Use the product-owned, gated invite mechanism that already exists in invitus (CommittedMe uses it).

#### REQ: invite-gated

Every co-host invite is stamped with a dedicated gate `askstage.cohost_seat` and a product-owned target type `askstage_cohost` (added to `IsProductOwnedTargetType` and to `InviteDbo.Validate`'s allowlist). It is minted only in-process by AskStage, never through the public `create_personal_invite` or `create_mass_invite` routes. It carries the show ID and Space ID (for the preview and the claim to resolve the show without a collection-group query), the target contact, and no Space member role and no account-level role. Because the gate is set, the PIN is the 18-digit crypto/rand PIN (`newInvitePin`), not the 4-digit one.

Example: the mint writes `gate: "askstage.cohost_seat"`, `targetType: "askstage_cohost"`, `targetIDs: [spaceID, showID]`, and the target contact; the show role stays on the happening, never in the invite's `memberRole`.

#### REQ: invite-claim-surface

The generic claim routes refuse a co-host invite: `ClaimPersonalInvite` (`/v0/invites/accept_personal_invite`) and `ClaimInvite` pass no `AllowGate`, so a gated invite answers `ErrInviteGated`. Only the AskStage-owned co-host claim route passes `AllowGate("askstage.cohost_seat")` and is the single path that can claim it. It binds the user to the contact, lists the user, and marks the invite accepted — no Space membership.

Example: a caller posts the co-host invite to `/v0/invites/accept_personal_invite` and gets 403 `invite_gated`, not a Space membership.

#### REQ: invite-preview-surface

`GetSpaceJoinInfo` (`/v0/space/join_info`) and `GetPersonal` refuse a gated invite with `ErrInviteGated` before returning anything, so neither `spaceID` nor the target contact brief can be extracted from the public routes. The signed-out preview is served by a dedicated AskStage route that returns only the show's title, date and the inviter's display name.

Example: a stranger who somehow holds the co-host `(inviteID, pin)` gets no `spaceID` and no contact brief from join_info; the AskStage preview shows only title, date and inviter name.

## Part 4 — Grant, claim and removal (normative)

**Problem → Rule (other writers).** The generic Calendarius participant routes (`add_participants`, `remove_participants`) run on managed show entries with `AllowManagedEntry`. The generic linkage routes refuse managed entries (`happening_linkage_policy.go:134`), so they are not a path. The participant routes must apply the same who-may rule as AskStage and must never strand a user ID in the listing. Who may add or remove host/moderator is Decision 3; the default is the existing grant table, applied identically on AskStage's route and the participant routes, so no route is a bypass.

#### REQ: grant-no-user

A role may be granted to a contact that has no user yet. The role is stored on the happening now, keyed by contact; access starts only when the invite is claimed and the user is listed. Until then the contact is a named, unbound contact with a stored role (state invited).

Example: the organiser picks an existing contact "Sam (email, not signed up)", chooses co-host, and the grant stores `host` on Sam's contact on the happening and mints the link; Sam has no access until they claim it.

#### REQ: grant-transaction

Granting reads, in order: the show (its state), the happening (role map and `userIDs`), the Space (`userIDs`), the contactus record, the actor's contact, and the target contact. It refuses when the show has no calendar entry or is cancelled/ended/deleted, when the actor may not grant that role, when the target contact is inactive or holds any Space member/authority role, or when the cap is full. It then writes the role key on the happening and, when the target contact is already bound to a non-member user, that user's ID into the happening's `userIDs` (state joined, no link). When the contact is bound to a member, only the role is written (member path). When the contact is unbound, only the role is written and a link is minted. The write rebuilds `relatedIDs` and bumps the event's version (`SaveHappeningUpdates`).

Example: granting co-host to an already-bound non-member contact writes the role key and the user's ID in one transaction, state joined; granting to an unbound contact writes only the role key and mints a link, state invited.

#### REQ: claim-transaction

The claim reads, in order: the invite (proof, gate, target contact, show), the show (state), the happening (role map and `userIDs`), the Space (`userIDs`), the whole contact set (to refuse a second bound contact), and the user record. It fails closed when the invite is not pending, the show is cancelled/ended/deleted, the target contact no longer holds host/moderator, the inviter no longer holds the authority to grant that role, the user is already bound to another contact, the target contact is bound to another user, or the cap is full. It then writes, in order: the contact brief's and contact document's `userID` (binding, rotating `bindingGeneration` and writing the authority event), the happening's `userIDs` (adding the user), and the invite's accepted status. It does NOT write `space.userIDs` and does NOT write a Space brief on the user record.

Example: claiming binds Sam to the one target contact and adds Sam to the happening's `userIDs`; the Space's `userIDs` and Sam's user record Space brief are untouched, so Sam reads the board through the API only.

#### REQ: removal-transaction

Removal reads the show, the happening, the Space, the contactus record, the actor's contact, the target contact, and any pending co-host invite for that contact and show, before writing. It verifies the actor may remove that role, then removes the role key (rebuilding `relatedIDs` and bumping the version), removes the user from the happening's `userIDs` (or the date's `userIDs`), and marks any pending invite revoked, in one transaction. The contact and its binding are left alone.

Example: the organiser removes Sam; one transaction drops the role key, drops Sam's ID from the happening's `userIDs`, and revokes Sam's unclaimed link; Sam's next board read is refused.

#### REQ: who-may-change

Who may add or remove host/moderator and the listing is one rule, applied identically on AskStage's route and on Calendarius's `add_participants` and `remove_participants`: host by the Space's owner/admin; moderator by owner/admin or the entry's host. When `remove_participants` removes a contact whose bound user is listed in the happening's `userIDs`, it removes that user ID in the same transaction, so removal never strands a user ID.

Example: a member host calling `remove_participants` to remove a moderator co-host is allowed (the existing rule), and the co-host's ID leaves `happening.userIDs` in the same transaction.

#### REQ: cohost-cap

A happening may hold at most 20 non-member co-host seats: each listed non-member user counts as one, and each unbound contact holding host or moderator (a pending invite) counts as one. Members never count. A grant or claim that would exceed 20 is refused and writes nothing.

Example: a show whose happening already lists 20 non-member co-hosts refuses a 21st grant with a list-full answer.

## Part 5 — Lifecycle (normative)

**Problem → Rule (lifecycle).** A planning show has no happening until it is dated (`SetShowDate` creates it; `RemoveShowDate` deletes it), and `ResolveCode` answers "not found" for a planning show, so the host board 404s before Publish. A co-host therefore needs a dated show to exist, a defined pre-publish landing, and a rule for every transition.

#### REQ: cohost-lifecycle

- Add a co-host: only when the show has a calendar entry (dated) and is not cancelled, ended or deleted. States allowed: planning (dated), scheduled, live.
- `RemoveShowDate`: refused while the show has any co-host (role, `userIDs` entry, or pending invite). The organiser removes co-hosts first.
- Publish: co-hosts and roles are unchanged. The invite preview already had the date; after Publish the board exists and the co-host reaches it by code.
- Cancel: roles and `userIDs` stay as stored. A cancelled show lists no queue and refuses approve, reject, present and submissions, but hide still works. No cleanup.
- End: `EndShow` does not touch the happening; roles and `userIDs` stay. The board still answers after End for hiding. No cleanup.
- Delete: deletes the calendar entry (removing every role and the `userIDs`) and revokes any pending co-host invite in the same transaction.

Example: an owner cannot add a co-host to an undated plan; after dating it they can; cancelling keeps the seat stored but inert; deleting the show removes the seat and revokes the link together.

## Part 6 — Contact changes (normative)

**Problem → Rule (contact changes).** Archiving, deleting, or changing a contact must make a co-host seat inert without a cross-module cleanup hook. The identity rule fails closed on an inactive, deleted, archived, excluded or ex-member contact, so the seat stops working the moment the contact is not active. A member co-host who leaves loses the seat because members are never listed.

#### REQ: cohost-contact-changes

- Contact archived, deleted or made inactive: the identity rule resolves no authority, so the seat stops working. The organiser sees the co-host as joined on a dead contact and can Remove or re-add. Archiving a contact that is a co-host must leave the contact not-active (status archived or excluded) so the rule fails closed — a contactus requirement tracked under the unmerged branch below.
- Contact status set to `excluded` or `ex-member`: same fail-closed answer.
- The person later becomes a member: the member path takes over; their `happening.userIDs` entry is now redundant. It is not counted by the cap (the cap counts non-members only) and grants nothing extra.
- A member co-host leaves the Space: leaving removes them from `space.userIDs`. They were never listed in the happening's `userIDs`, so the seat stops working. The organiser can re-add them as a non-member if wanted.

Example: a co-host whose contact is archived loses the board on their next read; a co-host later made a member keeps the role with no change; a member co-host who leaves the Space loses the one show's board unless the organiser re-adds them as a non-member.

## Part 7 — One date of a recurring happening (normative)

**Problem → Rule (per-date).** AskStage today creates single shows only: `readMarkedShowEntry` rejects any happening with `Type != HappeningTypeSingle` (`show_entry_readers.go:120`), and there is no per-date board or code. So a recurring AskStage show does not exist yet. What is built now is the shared calendar-level per-date role resolution on the day record, usable by any recurring happening (for example weekly calls). The AskStage screens for "a different co-host per date of an AskStage series" wait for recurring AskStage shows.

#### REQ: series-per-date-model

Roles on date D = the series roles, minus `notParticipating`, plus that date's `related`. An outsider has access on date D if listed in the happening's `userIDs` or in that date's `userIDs`, AND holds a role by that rule. A date-only `userIDs` entry grants no Firestore client read of the day record (the Firestore rule checks only top-level `userIDs`), so a date-only co-host's access is API-only.

Example: a permanent co-host on the series "Weekly Q&A" is in the series roles and the happening's `userIDs` and holds host on every date.

Example: a different co-host per date — date 2 March carries `related.contacts.Pat.rolesOfItem.host` and Pat in that date's `userIDs`; Pat is host on 2 March only, other dates are unaffected.

Example: a permanent co-host declines one date and another steps in — the permanent co-host is in `notParticipating` on 2 March (`reason: "declined"`), and Pat is added to that date's `related` and `userIDs`. On 2 March the permanent co-host is removed and Pat is host; on every other date the permanent co-host holds host.

#### REQ: series-not-participating

`notParticipating` is keyed by contact ID → `{ reason (required: "declined" | "excluded" | "other"), comment (optional, at most 200 characters), by (the user who recorded it), at (time) }`. It only removes a role for that date; it never grants. Removing the entry restores the person. `declined` may be recorded by the person themselves or by an organiser; the comment is visible to organisers only. Each of `related`, `userIDs` and `notParticipating` holds at most 20 entries per date.

Example: Sam sets themselves `notParticipating` for one date with reason "declined"; the organiser sees the reason (and any comment), other co-hosts do not; removing the entry puts Sam back on that date.

## Part 8 — Stored data

Zero new records. Every record and field below is read or written by this feature. The three day-adjustment fields are APPROVED 2026-11-16; every other new field or changed meaning is NEEDS APPROVAL.

| Record | Field | R/W | Shape |
|---|---|---|---|
| Happening (show entry) `spaces/{space}/ext/calendarius/happenings/{id}` | `userIDs` | read (non-member path), written (grant/claim add, removal removes) | EXISTING field; meaning changes from "snapshot of Space users" to "explicit non-member co-host list" — NEEDS APPROVAL |
| Happening (show entry) | `related.contactus.contacts.{id}.rolesOfItem.host` / `.moderator` | read (lookup, removal), written (grant, removal) | EXISTING — roles already stored here (`participant_role.go:72`) |
| Contactus Space module `spaces/{space}/ext/contactus` | `contacts.{id}.userID`, `contacts.{id}.roles` | read (identity rule), written (claim binds `userID`) | EXISTING |
| Contact document `spaces/{space}/ext/contactus/contacts/{id}` | `userID`, `roles`, `status`, `bindingGeneration` | read (identity rule), written (claim binds `userID`, rotates generation) | EXISTING |
| Authority event `spaces/{space}/ext/contactus/authorityEvents/{id}` | whole record | written (claim's binding transition) | EXISTING |
| Invite `ext/invitus/invites/{id}` | `gate`, `targetType`, `targetIDs`, `toSpaceContactId`, `pin`, `status`, `fromUserID` | read (preview, claim), written (mint, claim, revoke) | EXISTING — new `gate` VALUE `askstage.cohost_seat` and new `targetType` VALUE `askstage_cohost` (allowlist changes, not a shape change); no show role in `memberRole` or `roles` |
| Show `spaces/{space}/ext/askstage/shows/{showID}` | `state` | read (grant/claim/removal lifecycle check) | EXISTING |
| Space `spaces/{space}` | `userIDs` | read (member path, cap), not written | EXISTING, unchanged |
| User record `users/{uid}` | Space brief | not written (the claim skips it) | EXISTING, unchanged |
| Day adjustment `spaces/{space}/ext/calendarius/days/{date}` → `happeningAdjustments.{happeningID}` | `related` | read, written (per-date role) | NEW — APPROVED 2026-11-16 |
| Day adjustment → `happeningAdjustments.{happeningID}` | `userIDs` | read, written (per-date access) | NEW — APPROVED 2026-11-16 |
| Day adjustment → `happeningAdjustments.{happeningID}` | `notParticipating` | read, written (per-date removal) | NEW — APPROVED 2026-11-16 |

**Sizes.** A happening: at most 20 non-member co-host seats (`REQ: cohost-cap`). A date's `related`, `userIDs` and `notParticipating`: at most 20 entries each.

## Part 9 — Security

One row per attack; the rule that stops it is in the same row.

| Attack | Rule that stops it |
|---|---|
| A non-member adding themselves to `userIDs` | Every write goes through the Go backend; the Firestore rules have no allow-write. Grant and claim write `userIDs` only after the access rule passes in the transaction. |
| A moderator granting host | The grant rule allows host only to owner/admin (`show_role_grants.go:213-232`); the relaxed non-member path keeps that table. |
| A co-host of show A acting on show B | Role and `userIDs` are per happening (or per date); `ShowEntryRoles` resolves against the one entry named by the show ID. |
| A removed co-host with a cached role | No role cache: `authorize()` re-reads roles on every check and every retry (`facade.go:199-231`, `staffCall.recheck` `:314-320`). |
| Invite link forwarded to a third person | Single-use and gated; a second claimant gets `ErrInviteClaimedByAnother`; the PIN is compared in constant time (`claim_personal_invite.go:invitePinMatches`) and is 18 crypto/rand digits because the invite is gated. |
| The generic invite routes escalating to Space membership | The invite is gated `askstage.cohost_seat`; `ClaimPersonalInvite` and `ClaimInvite` pass no `AllowGate`, so they answer `ErrInviteGated`; only the AskStage claim route (which writes no Space membership) passes the gate. |
| Join-info leaking `spaceID` or the contact brief | `GetSpaceJoinInfo` and `GetPersonal` refuse a gated invite; the preview route returns only title, date and inviter name. |
| A user bound to two contacts | The identity rule resolves only exactly one bound contact, else fail closed; the claim refuses a user already bound to another contact; one contact per user per Space. |
| A listed outsider reading the whole Space from the browser | A listed user can read only the documents that list them (Firestore `isUserListedOnDoc`). The happening `userIDs` no longer holds members, and the askstage paths are backend-only (`firestore.rules`). Whether the happening document itself stays readable by a listed outsider is Decision 4. |
| An archived or excluded ex-member keeping authority | The non-member path requires an active contact not `excluded`/`ex-member` and a user not in `space.userIDs`; members are never listed, so leaving never leaves a listing behind. |
| A by-code answer revealing a Space or show identifier | By-code routes and answers carry only the public code (`api.go`, `bycode.go`); the staff board carries code, title, description and start, never an identifier. |

## Part 10 — Build split (implementation slices, in order)

Prerequisites (unmerged, labelled as such): **contactus PR 152** (`contactus-152-fix` branch) — the second-contact bind fix and archive/deactivate for non-member contacts; **sneat-go PR 1399** (`askstage-wiring` branch) — the `pkg/modules/askstage` host wiring. No slice below lands before its prerequisite. Each slice is independently landable; the first is the smallest safe one.

1. **Safe listing + access rule + grant/removal in calendarius (smallest useful slice).** Stop all five `userIDs` snapshots; create show entries with an empty list; clear existing snapshots in a one-time migration. Resolve the non-member path from the happening's `userIDs` and relax "a grant of host or moderator must name a member" to allow a clean outsider contact; extend `ShowEntryRoles` to answer the same. Add grant and removal operations that rebuild `relatedIDs`, bump the version, and remove the user from `userIDs`; make `remove_participants` clean `happening.userIDs`. Ship empty-`userIDs` creation, grant, and removal together.
2. **Invitus gated co-host invite.** Add gate `askstage.cohost_seat`, product-owned target type `askstage_cohost`, the AskStage mint, and the `GetSpaceJoinInfo`/`GetPersonal` refusal of gated invites.
3. **AskStage co-host claim and backend routes.** The claim (bind contact + list user + accept invite, no Space membership), grant/remove/list routes on the planned show (owner/admin), the invite-link mint, and the signed-out preview (title, date, inviter).
4. **AskStage frontend screens.** "Add a co-host" on the planned show page, the invite link and copy action, the signed-out preview, the post-claim landing (board, or "not published yet"), and the state column (invited/joined) with Remove.
5. **sneat-go host wiring** (after sneat-go PR 1399). Wire the new calendarius and invitus ports into the AskStage facade.
6. **Per-date roles on the day record.** Add `related`, `userIDs` and `notParticipating` to `HappeningAdjustment`, relax the "whole entry only" rule for that one place, and wire the per-date grant/removal/not-participating. Recurring AskStage shows (a board and code per date) are a later feature, not this one.

## Acceptance criteria

#### AC: add-cohost

**Requirements:** co-host-seat#req:add-cohost-screen

An owner or admin opens the planned show page of a dated show, adds a co-host by picking or creating a contact and choosing a role, and the page lists that contact with state invited or joined and a Remove action; an undated, cancelled or ended show offers no Add.

#### AC: state-and-remove

**Requirements:** co-host-seat#req:cohost-state-and-remove

The planned show page lists each co-host as invited or joined; Remove drops the role, drops the user ID and revokes any pending invite in one transaction, and the co-host's next board read is refused.

#### AC: invite-link-preview

**Requirements:** co-host-seat#req:cohost-invite-link

Opening the link signed out shows only the show's title, date and the inviter's name, with no Space or show ID in the URL or the preview; the only action is sign in or register.

#### AC: claim-no-space-membership

**Requirements:** co-host-seat#req:cohost-claim

Claiming binds the user to the target contact and adds the user to the happening's `userIDs`, but does not add the user to `space.userIDs`, writes no member role on the contact and no member Space brief on the user record; a second claimant of the same link is refused, and a retry by the same user answers success.

#### AC: board-by-role

**Requirements:** co-host-seat#req:cohost-board, co-host-seat#req:cohost-role-levels, co-host-seat#req:cohost-cannot-see

A co-host at host level can present, mark answered, open/close submissions and end; a moderator can approve, reject and hide only; both reach the board by code, and neither reaches any other show, the plans route, publish, cancel, payments or Space settings.

#### AC: access-rule

**Requirements:** co-host-seat#req:access-member-path, co-host-seat#req:access-nonmember-path, co-host-seat#req:access-fail-closed, co-host-seat#req:access-listing-rule, co-host-seat#req:access-d10

A member keeps the role as today. A non-member holds host or moderator only when not in `space.userIDs`, listed in the happening's `userIDs`, and resolved to exactly one active, non-excluded contact that holds the role. Zero or two bound contacts, an inactive or excluded contact, or absence from the listing holds nothing. A member is never listed and never counted. A non-member moderator is allowed for that one show; a non-contributor member moderator is refused and does not gain moderation by leaving.

#### AC: grant-claim-removal

**Requirements:** co-host-seat#req:grant-no-user, co-host-seat#req:grant-transaction, co-host-seat#req:claim-transaction, co-host-seat#req:removal-transaction

Granting to an unbound contact stores the role and mints a link; granting to a bound non-member stores the role and adds the user, joined; granting to a bound member stores only the role. Claiming writes no `space.userIDs` and no user Space brief. Removal drops the role, drops the user ID, and revokes the pending invite in one transaction.

#### AC: invite-gated

**Requirements:** co-host-seat#req:invite-gated, co-host-seat#req:invite-claim-surface, co-host-seat#req:invite-preview-surface

A co-host invite carries `gate: askstage.cohost_seat` and `targetType: askstage_cohost`; the generic claim routes answer `ErrInviteGated`; `GetSpaceJoinInfo` and `GetPersonal` refuse it; only the AskStage claim route (passing `AllowGate`) can claim it, and the preview shows only title, date and inviter name.

#### AC: lifecycle

**Requirements:** co-host-seat#req:cohost-lifecycle

An undated, cancelled or ended show offers no Add; `RemoveShowDate` is refused while co-hosts exist; a deleted show removes every role and revokes pending invites; a cancelled or ended show keeps roles and `userIDs` as stored.

#### AC: contact-changes

**Requirements:** co-host-seat#req:cohost-contact-changes

An archived, deleted, excluded or inactive contact resolves to no authority; a co-host later made a member keeps the role; a member co-host who leaves the Space loses the seat unless re-added as a non-member.

#### AC: one-date-series

**Requirements:** co-host-seat#req:series-per-date-model, co-host-seat#req:series-not-participating

Roles on a date equal the series roles minus `notParticipating` plus that date's `related`; a permanent co-host holds every date, a date-only co-host holds one date, and `notParticipating` removes a person from one date only and never grants; each field holds at most 20 entries per date.

#### AC: cap

**Requirements:** co-host-seat#req:cohost-cap

A happening that holds 20 non-member co-host seats (listed users plus unbound role holders) refuses a 21st grant with a list-full answer and writes nothing.

#### AC: who-may-change

**Requirements:** co-host-seat#req:who-may-change, co-host-seat#req:access-check-in-transaction

Host is granted or removed only by owner/admin; moderator by owner/admin or the entry's host; `remove_participants` removes a listed user ID in the same transaction; every authority check runs inside the write transaction and is re-checked on retry.

## Decisions for the owner

Each item is a real product choice the rules leave open. The resolution written above follows the default.

### Decision 1: may an outside co-host end the show

**Context:** host level can present, mark answered, open/close submissions and end the show; moderator can approve, reject and hide. The owner said to promote "the co-host idea" and to ask whether an outside co-host may end the show.

**Options:**
- (a) Offer both roles, and an outside co-host may end the show (host level unchanged).
- (b) Offer both, but an outside co-host may not end (end stays owner/admin or member host).
- (c) Offer only moderator to outsiders.

**Trade-offs:** (a) is the smallest change and matches "co-host can run the show", but lets a hired stranger end the show; (b) splits the host level; (c) undersells the co-host idea.

**Default if not decided:** (a).

### Decision 2: D10 for a non-member moderator

**Context:** D10 says a moderator must also be a Space contributor. A non-member has no Space role, so D10 blocks the new path. The proposal is that the non-member path satisfies D10 for that one show only, and a member who is not a contributor is still refused.

**Options:**
- (a) A non-member moderator is a moderator of that show and nothing else.
- (b) Keep D10 strict: a non-member can be a host but never a moderator.

**Trade-offs:** (a) makes a hired moderator usable; (b) preserves D10 verbatim but removes the moderator offer for outsiders.

**Default if not decided:** (a).

### Decision 3: who may add or remove a co-host

**Context:** the existing grant table lets the Space's owner/admin grant host, and owner/admin or the entry's host grant moderator. The journey's Add action sits on the owner/admin planned show page.

**Options:**
- (a) Reuse the existing table everywhere (owner/admin; host may add or remove a moderator). No new rule; the AskStage UI is owner/admin but a host may use the Calendarius participant routes.
- (b) Owner and admin only. Requires Calendarius to refuse host/moderator changes by a host on managed show entries.

**Trade-offs:** (a) is the smallest change and reuses a rule that already exists; (b) is tighter but adds a managed-entry special case.

**Default if not decided:** (a).

### Decision 4: the Firestore read surface of a listed outsider

**Context:** a user listed in `happening.userIDs` can read the happening document from the browser via `isUserListedOnDoc()`. After the snapshot removal, `userIDs` holds only non-member co-hosts, but the document still carries `createdBy` (the creator's UID) and `relatedIDs` (strings that name the Space and the contact IDs of role-holders). The co-host's board, questions and votes are already backend-only, so the co-host needs nothing from this read.

**Options:**
- (a) Accept the read and document exactly this surface (title, schedule, slots, `createdBy` UID, contact IDs, and the ≤20 co-host UIDs).
- (b) Change the Firestore rules so `calendarius/happenings` and `calendarius/days` are readable by Space members only (`isSpaceMember`), not by a merely-listed outsider; the co-host gets everything through the API. Requires a rules change in sneat-firebase and verification that members still read happenings client-side.

**Trade-offs:** (a) needs no rules change but leaks one member's UID and contact IDs; (b) closes the leak and keeps the by-code "no Space ID" promise, at the cost of a rules change.

**Default if not decided:** (b).

## Out of Scope

- A list or directory of co-hosts, vetting, or any payment from AskStage to a co-host — the creator brings their own co-host and pays off-platform.
- Any change to the organiser routes (create, edit, delete, plan, publish, cancel, date): they stay owner/admin only.
- Any change to the member path or to the existing grant table for host/moderator among members, beyond the relaxation decided here.
- A per-user roles map: roles stay keyed by contact on the happening.
- Changing the Space's `userIDs` or the user record for a non-member: the claim writes neither.
- Recurring AskStage shows (a board and code per date). The per-date role resolution on the day record is built now; the AskStage series screens wait for recurring shows.

## Open Questions

- The exact wording and placement of the job-post template fields on the freelance site — the template is a copyable text block, not an AskStage integration.
- Whether the invite email/sms is sent by AskStage or copied as a link; the journey above assumes a link the organiser copies and sends.
- Whether the co-host invite's Space ID travels inside `targetIDs` or on a dedicated invite field, and whether the invite's `roles` stays empty by leaving `SpaceID` empty on the record — a build detail to confirm with the invitus owners.

---

*This document follows the https://specscore.md/feature-specification*
