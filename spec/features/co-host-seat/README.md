---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Co-host seat — one show's board for a person outside the Space

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/co-host-seat?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

A co-host — for example a freelancer hired through a job post — gets the question board of one show without becoming a member of the Space. The organiser adds a co-host from the planned show page, picks or creates a contact, chooses a role, and gets a single-use link to send. The co-host opens the link, sees the show and who invited them, signs in, and lands on that show's host board. Roles stay keyed by contact on the happening, as today; access is granted by listing the user in the happening's `userIDs`, not by joining the Space.

## Problem

Today only a member of the Space can hold the host or moderator role of a show. The role is stored on the happening keyed by contact, and the identity rule that resolves a user to that contact requires the user to be in the Space's `userIDs` with exactly one active-member contact. A freelancer hired for one show would have to join the Space, which gives them the whole Space subtree — far more than one show's board.

The owner decided (2026-11-16) not to do that:

1. "We actually don't need to add user to space to give access. User can be added to specific records - check userIDs on happening record. We can add user on happening without adding to space. Same for one of a series - can add to happening adjustment."
2. "roles by contact is right way to do as this way you can assign roles to a not yet registered user and you can always lookup contact id by user id and vice versa." No per-user roles map.
3. The earlier rule "hosts and moderators must be members of the Space" is relaxed: a host or moderator role may be held by a Space member, OR by a contact whose bound user is listed in that happening's `userIDs`.
4. "a user can be linked only to a single contact in a space."
5. Promote the co-host idea at every stage; no list or directory of co-hosts; creators bring their own co-host or post a job on freelance sites; once a show profile exists, offer a job-post template built from the show profile. The guide page may mention co-host features before they exist; they are to be built promptly.

These are decisions, quoted here as decided and not reopened in this document.

Facts read in the code on 2026-11-16 (origin/main of each repository, except AskStage which is this worktree). Two facts differ from the brief and are called out inline:

- The happening record does embed `userIDs` (`dbmodels.WithUserIDs`, `backend/dbo4calendarius/happening_dbo.go:26`), but today it is a snapshot of the Space's `userIDs` taken at creation (`happening_create.go:140`, `happeningDbo.UserIDs = params.Space.Data.UserIDs`) and the show-role identity rule does not read it — it reads the Space's `userIDs` (`show_role_grants.go:278`). So "userIDs on happening record" exists as a field but is not an access list yet.
- The happening adjustment record does NOT carry `userIDs` and may NOT carry a show role. `HappeningAdjustment` is only `Slots` (`adjustments.go:11-12`) and `SlotAdjustment` is only `Adjustment`, `Cancellation` and `RequestIDs` (`adjustments.go:32-37`); the grant rule says show roles go on the whole entry only, never a slot or day adjustment (`show_role_grants.go:29`, `:381-384`). So "one date of a series" needs a new field, listed in Stored data.

### The existing access checks (verified)

- AskStage `authorize()` (`backend/facade4askstage/facade.go:203-232`): owner/admin pass everything; the organiser level returns forbidden unless owner/admin (`:214-217`, so `plan.go` stays owner/admin only); a participant `host` role passes every staff level with no Space-role check (`:220-226`); a participant `moderator` role passes only the moderator level and only when the user is also a Space `contributor` (decision D10, `:227-230`).
- Staff levels and their routes: moderator = approve, reject, hide (`moderate.go:106-111`, `:189-191`, `:317-318`); host = present, finish, set submissions, end (`host.go:19-35`, `:156-175`, `end.go:33-39`); organiser = create, edit, delete, plan, publish, date, cancel (`plan.go:80-92`, `:254-260`).
- The staff board and the staff commands are reached by code only; no route, body or answer carries a Space or show ID (`backend/api4askstage/api.go:33`, `:1-7`; `bycode.go:19-27`). Route paths are in `handlers.go:21-37`.
- Roles are keyed by contact on the happening's `related.contactus.contacts.{id}.rolesOfItem` map (`participant_role.go:72`, `:197-198`).
- Who may grant or remove a role (`show_role_grants.go:213-232`): host only by the Space's owner/admin; moderator by owner/admin or the entry's host. A grant of host or moderator must name a contact bound to a member (`:298`); removal never needs that.
- The identity rule (`show_role_grants.go:162-193`, read in the transaction that makes the write): the Space lists the user in `userIDs`; the contactus Space record has exactly one contact brief bound to the user holding `member` and not `excluded`/`ex-member`; that contact's document exists, is active, holds `member` and is not `excluded`/`ex-member`. Zero or more than one bound contact gives no authority (fail closed).
- `ShowEntryRoles` reads the entry, then the Space record, then resolves the user by the same identity rule, and returns the roles of the one resolved contact (`show_entry_readers.go:41-62`).

## Part 1 — Behaviour (normative)

The journey, with the screens named. Screens are named in plain words; the frontend is not built yet, so the exact component names are a build detail. Every screen's entry and exit are stated.

#### REQ: add-cohost-screen

The organiser's planned show page gets an "Add a co-host" action. Entry: the planned show page (the page already reached from My shows; `plan.go` owner/admin only, unchanged). The action opens a small step that (a) picks an existing contact or creates a contact (name, email or phone), then (b) chooses the role (see Decision 1; default offers both host-level "co-host" and "moderator"), then (c) produces a link to send. Exit: back to the planned show page, which now lists the co-host with state invited and a Remove action. The screen works for a show in planning, scheduled or live; a cancelled or ended show offers no Add.

Example: an owner opens the planned show page for "Monday Q&A", taps "Add a co-host", picks the contact "Sam", chooses co-host (host level), and gets a link; the page then shows "Sam — invited".

#### REQ: cohost-invite-link

The link is a single-use personal invite. It names the target contact and the show, and carries the invite's own proof (ID and PIN). Opening it signed out shows a preview: the show's title, date, and the name of who invited them — and nothing else. It never carries a Space ID or show ID in the URL or in what the preview shows. Entry: the link. Exit: the preview's only action is to sign in or register; after that the same link is claimed.

Example: Sam opens the link on a phone with no account, sees "Monday Q&A — Monday 19:00 — invited by the organiser", and a "Sign in to help run this show" button.

#### REQ: cohost-claim

Claiming the link after sign-in binds the signed-in user to the target contact, adds the user to the happening's `userIDs`, and grants the contact's already-stored role. It does NOT add the user to `space.userIDs`, does NOT write a Space brief with member roles on the user record, and does NOT make the contact a member. The claim is single-use: a second sign-in with the same link is refused as already claimed by another user. Entry: the preview's sign-in. Exit: the show's host board.

Example: Sam signs in and is taken straight to Monday Q&A's host board; the Space's member list does not gain Sam, and Sam's account has no new Space in its switcher.

#### REQ: cohost-board

The co-host sees exactly what their role allows on the show's host board, using the existing route levels. Entry: the claim, or later the board's code. Exit: the show's end state (the board still answers after End, when hiding still works) or removal.

Example: a co-host at host level sees the waiting queue, the controls, and the host actions; a moderator sees the queue and the approve/hide actions only.

#### REQ: cohost-role-levels

What the co-host can do on the board is the existing staff level, nothing more and nothing less: host level (the product calls this "co-host") can present questions, mark answered, open/close submissions and end the show; moderator level can approve and hide only. Whether an outside co-host may end the show is Decision 1.

Example: a moderator taps "present question" and gets forbidden; a co-host (host level) taps it and the question goes on air.

#### REQ: cohost-cannot-see

The co-host can see only their one show's board, and cannot see or act on anything else in the Space: no other shows, no member or contact list, no planning or publish screens, no cancel, no payments, no Space settings. The organiser routes stay owner/admin only.

Example: the co-host's account lists no AskStage Space; a direct call to the plans route for the Space answers "show not found", the same answer a stranger gets.

#### REQ: cohost-state-and-remove

The organiser's planned show page shows each co-host with a state — invited (link not yet claimed) or joined (claimed) — and a Remove action. Remove revokes the seat in one transaction (see Part 3). Entry: the planned show page. Exit: the same page, with the co-host gone and their board access gone at once.

Example: the organiser removes Sam; Sam's next board read is refused, and the show's userIDs no longer lists Sam.

## Part 2 — The exact access rule (normative)

#### REQ: access-member-path

The member path is unchanged: a user who is a member of the Space, whose exactly one active-member contact holds the role on the happening, keeps the role as today. The identity rule, the grant rule and `ShowEntryRoles` read exactly what they read today for this path.

Example: a Space member who is already a moderator of a show keeps moderating after this feature lands, with no migration.

#### REQ: access-nonmember-path

A user counts as host or moderator of a show when, and only when: exactly one contact in the Space is bound to the user; that contact holds the role on the happening; and the user is listed in the happening's `userIDs`. The user need not be in the Space's `userIDs` and need not hold a Space role.

Example: a freelancer whose one contact holds `host` on Monday Q&A and whose user ID is in Monday Q&A's `userIDs` passes the host check for that show, and for no other show.

#### REQ: access-fail-closed

Zero bound contacts, or more than one bound contact, gives no role — the same fail-closed answer as the identity rule today. A user in the happening's `userIDs` with no bound contact, or with two bound contacts, holds nothing.

Example: a user listed in the happening's `userIDs` but bound to two contacts in the Space reads as no role, so no board.

#### REQ: access-check-in-transaction

Every check that decides a write — who may grant, who may remove, and the claim's binding — runs inside the transaction that makes the write, as today, reading the happening, the Space, the contactus record and the contact document before any write. A role removed between two attempts is re-checked on the retry.

Example: a co-host demoted between two attempts of a write is refused on the retry before anything is written.

#### REQ: access-d10

The D10 rule "a moderator must also be a contributor of the Space" stays as is for a member. For a non-member who passes the new path, the new path satisfies the requirement for that one show only (proposal; see Decision 5): they are a moderator of that show and nothing else.

Example: a hired moderator who is not a Space contributor approves a question on their one show; the same person is still not a contributor of the Space and cannot moderate any other show.

## Part 3 — Grant, claim and removal (normative)

These are the transactions. Each reads before it writes, and each re-checks the access rule inside the write transaction.

#### REQ: grant-no-user

A role may be granted to a contact that has no user yet. The role is stored on the happening now, keyed by contact; access starts only when the invite is claimed and the user is added to the happening's `userIDs`. Until then the contact is just a named, unbound contact with a stored role.

Example: the organiser picks an existing contact "Sam (email, not signed up)", chooses co-host, and the grant stores `host` on Sam's contact on the happening; Sam has no access until they claim the link.

#### REQ: grant-transaction

Granting reads, in order: the happening (the role map and its `userIDs`), the Space (`userIDs`), the contactus record (the one bound contact), and the contact document — then writes the role key on the happening and, when the contact is already bound to a user, that user's ID into the happening's `userIDs`. If the contact has no user, the role is written alone and no `userIDs` change is made. Nothing else is written.

Example: granting co-host to an already-bound contact writes the role key and the user's ID into the happening's `userIDs` in one transaction; granting to an unbound contact writes only the role key.

#### REQ: claim-transaction

The claim reads, in order: the invite (its proof, target contact and show), the target contact, the whole contact set (to refuse a second bound contact), the happening, and the user record — then writes, in order: the contact brief's and contact document's `userID` (binding), the happening's `userIDs` (adding the user), and the invite's accepted status. It does NOT write `space.userIDs` and does NOT write a Space brief on the user record. It fails closed if the user is already bound to a different contact, or the target contact is bound to another user.

Example: claiming binds Sam to the one target contact and adds Sam to the happening's `userIDs`; the Space's `userIDs` and Sam's user record Space brief are untouched, so Sam reads the happening document but not the Space subtree.

#### REQ: removal-transaction

Removal reads the happening and the contact, then removes the user from the happening's `userIDs` and removes the role key from the contact in one transaction. A removed co-host loses the role and the read of the happening together. The contact and its binding are left alone (removing a seat does not delete the contact).

Example: the organiser removes Sam; one transaction drops the role key and Sam's ID from the happening's `userIDs`, and Sam's next board read is refused.

#### REQ: cohost-lifecycle

- Show deleted: deleting the show deletes its calendar entry, which removes every role on it (existing rule). The happening's `userIDs` goes with the record. A deleted show has no seat.
- Show cancelled or ended: the roles and `userIDs` stay as stored. A cancelled show lists no queue and refuses approve, reject, present and submissions, but hide still works (existing T4b); an ended show refuses approve, reject, present and submissions, but hide still works. No cleanup is required.
- Contact deleted or archived: the identity rule fails closed — an inactive, deleted or archived contact resolves to no authority, so the seat stops working. The organiser sees the co-host as joined on a dead contact and can Remove or re-add.
- The same person later made a real member: the member path takes over; the happening's `userIDs` entry is then redundant but harmless. The role is still the contact's.
- A member co-host leaves the Space: leaving removes the user from `space.userIDs`; if the user is still in the happening's `userIDs` and their one contact still holds the role, the non-member path keeps the seat working for that one show. The organiser can Remove to end it.

Example: a co-host who is later made a member keeps their role with no change; a member co-host who leaves the Space keeps their one show's board while the happening still lists them.

## Part 4 — One of a series (normative)

A series is one recurring happening whose whole entry carries the roles and `userIDs`. A single-date show is the same entry (one show = one happening).

#### REQ: series-regular-cohost

The regular co-host of a series is granted on the series happening, exactly like a single show. The role and the happening's `userIDs` are on the whole entry, so the co-host holds the role for every date.

Example: a co-host granted on the series "Weekly Q&A" sees the board for every date of the series.

#### REQ: series-one-date

A co-host for one date of a series is granted on that date's adjustment. The adjustment record today carries no `userIDs` and no role map, and the grant rule forbids a show role there, so this needs a new field and a relaxed rule — see Stored data and Decision 6. Until that field exists, a one-date co-host is not possible; the workaround is a single show, not a series date.

Example: for the date 2 March of "Weekly Q&A", the organiser adds a co-host that holds the role for that date only; other dates are unaffected.

## Part 5 — Stored data

The intent is zero new records. Every record and field below is read or written by this feature.

| Record | Field | R/W | Shape |
|---|---|---|---|
| Happening (show entry) `spaces/{space}/ext/calendarius/happenings/{id}` | `userIDs` | read (identity rule) and written (grant/claim adds, removal removes) | EXISTING — already embedded via `dbmodels.WithUserIDs` (`happening_dbo.go:26`); no shape change, newly used as an access list |
| Happening (show entry) | `related.contactus.contacts.{id}.rolesOfItem.host` / `.moderator` | read (lookup, removal) and written (grant, removal) | EXISTING — roles already stored here (`participant_role.go:72`) |
| Contactus Space module `spaces/{space}/ext/contactus` | `contacts.{id}.userID`, `contacts.{id}.roles` | read (identity rule), written (claim binds `userID`) | EXISTING |
| Contact document `spaces/{space}/ext/contactus/contacts/{id}` | `userID`, `roles`, `status` | read (identity rule), written (claim binds `userID`, roles) | EXISTING |
| Invite `invites/{id}` | whole record (reuses `targetType`/`targetIDs`, `toSpaceContactID`, `memberRole`, `pin`) | read (claim), written (mint) | EXISTING — no new record and no new field; the co-host uses a new `targetType` VALUE, which is a code allowlist change, not a stored shape change |
| User record `users/{uid}` | `spaces.{space}` Space brief | not written (the claim skips it) | EXISTING, unchanged |
| Space `spaces/{space}` | `userIDs` | not written (the claim does not add); read on the member path | EXISTING, unchanged |
| Day adjustment `spaces/{space}/ext/calendarius/days/{date}` → `happeningAdjustments.{happeningID}.slots.{slotID}` | `userIDs` (and a role key if the role is stored there) | read and written for a one-date co-host | NEW — `SlotAdjustment` has no `userIDs` (`adjustments.go:32-37`); needs the owner's approval |

**Sizes.** Cap the number of non-member users per happening at 20 (`REQ: cohost-cap`). Reason: each listed user can read the happening document from the browser, so the list must stay bounded; and 20 matches the product's existing cap of 20 shows not yet started (`facade.go:66`, `ErrNotStartedLimit`). A grant that would exceed 20 is refused with a list-full answer.

#### REQ: cohost-cap

A happening may list at most 20 non-member users (members are not counted; the cap is on the seats this feature adds). A grant or claim that would exceed it is refused and writes nothing.

Example: a show whose happening already lists 20 non-member co-hosts refuses a 21st grant with a list-full answer.

## Part 6 — Build split (implementation slices, in order)

Each slice is independently landable and changes no API that another slice needs to guess at. The first is the smallest that lets a hired co-host moderate a text show.

1. **Calendarius access rule + grant, and the AskStage D10 relaxation (smallest useful slice).** In calendarius: resolve a user in the show-role identity rule from the happening's `userIDs` as well as the Space's, and relax "a grant of host or moderator must name a contact bound to a member" to allow a contact whose bound user is in the happening's `userIDs`; extend `ShowEntryRoles` to read the same. In askstage: let a non-member who passes the new path satisfy D10 for that one show (Decision 5). This alone lets a hired co-host whose seat was granted server-side moderate an existing text show through the already-built by-code host board and approve/hide routes.
2. **Invitus co-host claim variant.** A product-owned claim that binds the user to the target contact, adds the user to the happening's `userIDs`, writes no `space.userIDs` and no member Space brief on the user record, and is single-use. This turns "role stored now, access when claimed" into the link flow.
3. **AskStage backend routes.** Grant, remove and list co-hosts on the planned show (owner/admin), the invite-link mint, and the signed-out preview (title, date, inviter). Thin handlers over the calendarius and invitus ports; the organiser routes stay owner/admin.
4. **AskStage frontend screens.** "Add a co-host" on the planned show page, the invite link and copy action, the signed-out preview, the post-claim landing on the host board, and the state column (invited/joined) with Remove.
5. **sneat-go host wiring.** Wire the new calendarius and invitus ports into the AskStage facade. This is wire-and-configure only, matching the existing `pkg/modules/askstage` package.
6. **One date of a series.** Add the `userIDs` field (and, if the role is stored there, the role key) to the day adjustment, relax the "whole entry only" rule for this one case, and wire the grant/removal for one date.

## Part 7 — Security

The attack, and the rule that stops it.

- **A non-member adding themselves to `userIDs`.** Every write goes through the Go backend; there is no client write path in Firestore (the rules file has no allow-write). The grant and claim write `userIDs` only after the access rule passes in the transaction, and a plain member cannot grant host (only owner/admin can).
- **A moderator granting host.** The grant rule (`show_role_grants.go:213-232`) allows host only to owner/admin; a moderator may grant caller/speaker but never host or moderator. The relaxed non-member path keeps that table.
- **A co-host of show A acting on show B of the same Space.** The role and `userIDs` are per happening; `ShowEntryRoles` resolves the user against the one happening named by the show ID, so show B's happening does not list them and returns no role.
- **A removed co-host with a cached role.** There is no role cache: `authorize()` re-reads roles on every check and on every transaction retry (`facade.go:199-231`, `staffCall.recheck` `:314-320`). The only TTLs near a role are the 60-second code memory (`code.go:14`) and the 5-second vote-state copy (`vote.go:21`), neither of which caches a role. A removed co-host is refused on their next authorize.
- **Invite link forwarded to a third person.** The invite is single-use and names one target contact; a second claimant is refused (`ErrInviteClaimedByAnother`). The PIN is compared in constant time (`claim_personal_invite.go:invitePinMatches`).
- **A user bound to two contacts.** The identity rule resolves only when exactly one active-member contact is bound, else fail closed (`show_role_grants.go:76-79`, `:162-193`); the claim refuses a user already bound to another contact (`claim_personal_invite.go:269-290`); and the pending contactus 152 fix refuses a caller-supplied binding/authority role on create (`create_contact.go` on the `contactus-152-fix` branch). Decision 4 stands: one contact per user per Space.
- **The Firestore read surface of a listed user.** A user listed in the happening's `userIDs` can read that happening document from the browser, by `isUserListedOnDoc()` (`firestore.rules:51-62`), and nothing else: they are not a Space member (`isSpaceMember` is false), a subcollection document is readable only if it too lists the user in its own `userIDs`, and the AskStage paths (`askstage` module and extension) are excluded from client reads (`firestore.rules:164-166`, `:178-182`, `:279-283`). So the board, questions, votes and members stay backend-only; the co-host gets them only through the API, which enforces the role.
- **A by-code answer revealing a Space or show identifier.** The by-code routes and answers never carry a Space ID or show ID — only the public code (`api.go:1-7`, `:33`; `bycode.go:19-27`). The staff board answer carries the code, title, description and the show's start, never an identifier.

## Part 8 — Co-host promotion (product touchpoints)

Brief, product-level; no screens named beyond the above.

- **Create show.** The create flow offers "invite a co-host" after the show is saved, with one line on why: a co-host helps present and moderate questions.
- **Planned show page.** The "Add a co-host" action lives here (the main touchpoint, Part 1).
- **After publish.** The publish confirmation offers "get a co-host" with the same link flow.
- **Job-post template.** Once a show profile exists, offer a job-post template generated from the show profile: the title, the topic (description), the date, the length, the language, and what the co-host does (present questions, mark answered, open/close submissions, approve and hide). The creator copies it to a freelance site.
- **No directory, no vetting, no payment.** AskStage keeps no list or directory of co-hosts, does not vet anyone, and does not handle paying the co-host — the creator brings their own co-host or posts a job off-platform, and pays off-platform. The guide page may mention co-host features before they exist; they are to be built promptly.

## Acceptance criteria

#### AC: add-cohost

**Requirements:** co-host-seat#req:add-cohost-screen

An owner or admin opens the planned show page, adds a co-host by picking or creating a contact and choosing a role, and the page then lists that contact with state invited and a Remove action; a cancelled or ended show offers no Add.

#### AC: invite-link-preview

**Requirements:** co-host-seat#req:cohost-invite-link

Opening the link signed out shows only the show's title, date and the inviter's name, with no Space or show ID in the URL or the preview, and the only action is sign in or register.

#### AC: claim-no-space-membership

**Requirements:** co-host-seat#req:cohost-claim

Claiming binds the user to the target contact and adds the user to the happening's `userIDs`, but does not add the user to `space.userIDs` and writes no member Space brief on the user record; a second claimant of the same link is refused.

#### AC: board-by-role

**Requirements:** co-host-seat#req:cohost-board, co-host-seat#req:cohost-role-levels

A co-host at host level can present, mark answered, open/close submissions and end; a moderator can approve and hide only; both reach the board by code, and neither reaches any other show, the plans route, publish, cancel or payments.

#### AC: access-rule

**Requirements:** co-host-seat#req:access-nonmember-path, co-host-seat#req:access-fail-closed

A user with exactly one bound contact whose contact holds the role on the happening and who is listed in the happening's `userIDs` holds that role; zero or two bound contacts, or absence from the happening's `userIDs`, holds nothing.

#### AC: grant-claim-removal

**Requirements:** co-host-seat#req:grant-no-user, co-host-seat#req:grant-transaction, co-host-seat#req:claim-transaction, co-host-seat#req:removal-transaction

Granting to an unbound contact stores the role and no `userIDs` change; granting to a bound contact stores the role and adds the user to the happening's `userIDs`; removal drops both in one transaction; the claim writes no `space.userIDs` and no user Space brief.

#### AC: lifecycle

**Requirements:** co-host-seat#req:cohost-lifecycle

A deleted show removes every role; a cancelled or ended show keeps roles and `userIDs` as stored; an archived or deleted contact resolves to no authority; a co-host later made a member keeps the role; a member co-host who leaves keeps the one show's board while the happening still lists them.

#### AC: one-date-series

**Requirements:** co-host-seat#req:series-one-date

A co-host granted on one date's adjustment holds the role for that date only; other dates and the whole series are unaffected.

#### AC: cap

**Requirements:** co-host-seat#req:cohost-cap

A happening that lists 20 non-member users refuses a 21st grant with a list-full answer and writes nothing.

#### AC: security

**Requirements:** co-host-seat#req:access-check-in-transaction

No by-code answer carries a Space or show identifier; a listed non-member can read the happening document and nothing else from the browser; a removed co-host is refused on their next authorize; a moderator cannot grant host.

## Decisions for the owner

Each item is a real product choice the rules leave open. The resolution written above follows the default.

### Decision 1: which roles the organiser can hand to an outsider

**Context:** The two show roles differ in power. "Co-host" (host level) can present, mark answered, open/close submissions and end the show; "moderator" can approve and hide only. The owner said to promote "the co-host idea", and to ask whether an outside co-host may end the show.

**Options:**
- (a) Offer both, and let an outside co-host end the show (the host level, unchanged).
- (b) Offer both, but an outside co-host may not end the show (end stays owner/admin or member host).
- (c) Offer only moderator to outsiders; host level stays members.

**Trade-offs:** (a) is the smallest change and matches "co-host can run the show", but lets a hired stranger end the show; (b) splits the host level into two; (c) undersells the co-host idea.

**Default if not decided:** (a) offer both; an outside co-host may end the show.

### Decision 2: who may add a co-host

**Context:** The grant rule today lets the Space's owner/admin grant host, and the owner/admin or the entry's host grant moderator. The journey above assumes the organiser (owner/admin).

**Options:**
- (a) Space owner and admin only.
- (b) Owner/admin, and a show's host may add a moderator (mirrors the existing grant rule).

**Trade-offs:** (a) is simplest and keeps spending and staffing decisions with admins; (b) reuses an existing rule but lets a hired co-host hand out moderator seats.

**Default if not decided:** (a) Space owner and admin only.

### Decision 3: invite link lifetime and single use

**Context:** The link must not be a standing backdoor. Single use is assumed; lifetime is open.

**Options:**
- (a) Single use, expires when the show ends (or is cancelled or deleted).
- (b) Single use, fixed lifetime (for example 30 days) from mint.
- (c) Reusable until revoked.

**Trade-offs:** (a) is the tightest and needs no clock on the invite beyond the show's end; (b) handles shows far in the future; (c) is looser and needs explicit revoke.

**Default if not decided:** (a) single use, expires at show end.

### Decision 4: does the co-host need an account before the show

**Context:** The link can be opened signed out. The board is a signed-in staff route.

**Options:**
- (a) Sign-in required; the preview shows the show and who invited, and the claim happens after sign-in or registration.
- (b) A code-only board with no account.

**Trade-offs:** (a) reuses the existing staff route and the platform's sign-in; (b) removes friction but opens a shared-credential problem the board is not built for.

**Default if not decided:** (a) sign-in required.

### Decision 5: D10 for a non-member moderator

**Context:** D10 says a moderator must also be a Space contributor. A non-member has no Space role, so as written D10 blocks the new path. The proposal is that the new path satisfies D10 for that one show only.

**Options:**
- (a) The new path satisfies D10 for that one show: a non-member whose one contact holds moderator and who is listed in the happening's `userIDs` is a moderator of that show and nothing else.
- (b) Keep D10 strict: a non-member can be a host but never a moderator.

**Trade-offs:** (a) makes a hired moderator usable and changes D10 only for the non-member path; (b) preserves D10 verbatim but removes the moderator offer for outsiders.

**Default if not decided:** (a).

### Decision 6: one date of a series

**Context:** The owner said "same for one of a series - can add to happening adjustment", but the adjustment record has no `userIDs` and show roles are whole-entry only today.

**Options:**
- (a) Add a `userIDs` field to the day adjustment, store the one-date role there, and allow a one-date co-host.
- (b) Do not build one-date co-hosts now; a one-date seat is a single show instead.

**Trade-offs:** (a) is what the owner described and needs a new stored field (owner approval); (b) ships the feature with no new field but does not cover a series date.

**Default if not decided:** (a), gated on the owner approving the new field in Stored data.

## Out of Scope

- A list or directory of co-hosts, vetting, or any payment from AskStage to a co-host — the creator brings their own co-host and pays off-platform.
- Any change to the organiser routes (create, edit, delete, plan, publish, cancel, date): they stay owner/admin only.
- Any change to the member path or to the existing grant table for host/moderator among members, beyond the relaxation decided here.
- A per-user roles map: roles stay keyed by contact on the happening.
- Changing the Space's `userIDs` or the user record for a non-member: the claim writes neither.

## Open Questions

- Confirm the new field on the day adjustment (Part 5) is approved before the one-date slice is built.
- The exact wording and placement of the job-post template fields on the freelance site — the template is a copyable text block, not an AskStage integration.
- Whether the invite email/sms is sent by AskStage or copied as a link; the journey above assumes a link the organiser copies and sends.

The owner decisions above (Decisions 1 through 6) are open until the owner answers them.

---

*This document follows the https://specscore.md/feature-specification*
