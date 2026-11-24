# Backend slice 1: plan

Source of truth: `sneat-co/backstage` main `a45ce170`, `docs/qnastage/STORAGE_SHEETS.md`
(revision 13). The owner's approvals are dated 2026-11-14. "§X" below names the part of that
sheet. Nothing here adds a record, field, path or index.

## Package layout (`backend/`, after sourcer/bookius)

- `const4qnastage` - extension ID, collection names, fixed IDs, limits (§A Limits).
- `dbo4qnastage` - stored records: show, controls, open, page, question, person, vote tally, stamp.
- `dal4qnastage` - keys: the show under the Calendarius happening, its sub-records, the stamp.
- `facade4qnastage` - steps T0-T6c as functions over `dal.DB`; ports for roles and the happening.
  Tests run on `sneatcoretesting.NewMemoryDB()` (dalgo2memory, Firestore profile).

Happening key: `spaces/{space}/ext/calendarius/happenings/{h}` built from the Calendarius
contract constants (`sneat-ext-contracts/calendarius`); `calendarius/backend` is not imported
(the contract forbids it, and so does this repo's architecture check).

## Every stored field, and the sheet line that defines it

Each stored struct carries every field the sheet gives that record, with the sheet's names,
including fields later slices write, so reading a record and writing it back can never drop a
field. A value the sheet shows as `null` is a pointer, stored as `null` while unset (`current`,
`endedAt`, `decided`, `presentedAt`, `finishedAt`, `callIn`, and the show's `channel`, `level`,
`terms`, `outcome`, `charge`, `refund`, `room`, `stream`, `sweepAt`, `happeningCheckedAt`, `usage`).

| Record (path) | Fields (all carried) | Written by slice 1 | Sheet |
|---|---|---|---|
| show `…/happenings/{h}/ext/qnastage` | `kind`, `channel`, `level{priceMinor,currency,band,source,subscribers,readAt,confirmedBy,confirmedAt}`, `terms{version,refundTerms,by,at}`, `settings{visibility,callerSeconds,counters}`, `state`, `outcome`, `charge{id,state,lastSeq,cancelEpisode,dispute}`, `refund{reason,state,at}`, `moves{count}`, `room`, `stream{providerStreamID,destinations[{label,health}],intervals[{start,stop,confirmedAt}],measurement}`, `callInsAired`, `code`, `stampID`, `sweepAt`, `happeningCheckedAt`, `usage{questions,approved,votes,callIns,participants}`, `endedAt`, `createdBy`, `createdAt` | T0 sets `kind`, `settings`, `state`, `code`, `stampID`, `createdBy`, `createdAt`; the rest null or zero | Appendix B JSON; `endedAt` from T7 and the `kind + state + endedAt` index; `usage` keys from Sheet E |
| controls `…/board/controls` | `submissions`, `voting`, `current`, `rev`, `endedAt`, `stampID` | all | §A Controls |
| open `…/board/open` | `v`, `removedAt`, `current`, `stampID`, `nextNumber`, `page`, `pageChangedAt`, `statusOf`, `entries[{id,n,text,name,at,hidden}]` | all | §A Open |
| page `…/board/page-{k}` | `entries`, `changedAt` | all | §A Page |
| question `…/questions/{q}` | `text`, `author{userID,displayName}`, `status`, `number` (null until approved), `submittedAt`, `decided{by,at,action}`, `presentedAt`, `finishedAt`, `callIn{state,requestID,outcome}` | all but `callIn` | §A Question |
| person `…/people/{u}` | `displayName`, `firstSeenAt`, `pending{q:{text,at}}`, `mine{q:status}`, `votes{q:true}`, `callIn{questionID,state,prompts,promptID,expiresAt}` | all but `callIn` | §A Person |
| tally `…/voteCounts/{n}` | `counts{q:int}`, `total` | all | §A Vote tally |
| stamp `ext/qnastage/showStamps/{stampID}` | `v`, `removedAt`, `at`, `state`, `submissions`, `current`, `mode` | all | §A Stamp |
| code claim `ext/qnastage/slugNamespaces/show/claims/{code}` | the slugs package's own shape | T0 | Sheet D, Appendix D |

`charge.dispute` and `stream.destinations[].health` have no shape in the sheet; they are kept as
stored (`any`). The QnAStage space record `spaces/{space}/ext/qnastage` is not built.

## Facade functions: each transaction's reads and writes

All reads come before the first write. Existing records are changed with field updates of the
fields the step changes (never a whole-record write after a read); a record is written whole only
when the step creates it. No update holds one field path that is a prefix of another: `write`
refuses such an update before it reaches the database. No error is dropped inside a transaction.

| Step | Function | Reads | Writes | Bumps |
|---|---|---|---|---|
| T0 | `CreateShow` | before the tx: the happening through the port (fail closed); tx: S (retry: returns it) | S, C, O(v=0, current null), B(v=0, current null), claim (insert) | creates at 0 |
| T1 | `SubmitQuestion` | Q (retry: returns it), C, P | Q (insert); P whole if new, else `displayName`, `pending.q`, `mine.q` (+ drops past 50) | no |
| T2 | `Vote` | copy ≤ 5 s (C, S, O, changed closed pages); tx: P, tally n | P whole if new, else `votes.q`; tally whole if new, else `counts.q`, `total` | no |
| T3 | `ApproveQuestion` | Q, C, P(author), O | Q `status`,`number`,`decided`; P `pending.q` (delete), `mine.q`; O `v`,`nextNumber`,`entries` (+`page`, `pageChangedAt.k`); page-k insert on rollover; B `v`,`at` | yes |
| T4 | `RejectQuestion` | Q, C, P(author) | Q `status`,`decided`; P `pending.q` (delete), `mine.q` | no |
| T4b | `HideQuestion` (approved only) | Q, C, P(author), O, page-k if closed | Q `status`,`decided`; P `mine.q`; O `v`,`removedAt`,`statusOf.q`,`entries` or `pageChangedAt.k`; page-k `entries`,`changedAt`; B `v`,`removedAt`,`at` | yes |
| T4c | `RemoveOwnQuestion`, public question | Q, O, page-k if closed | Q `text`,`author.displayName`; when the public entry changed: O `v`,`removedAt`,`entries` or `pageChangedAt.k`; page-k; B `v`,`removedAt`,`at` | yes, unless a repeat |
| T4c | `RemoveOwnQuestion`, waiting question | Q | Q `text`,`author.displayName`,`status` (rejected),`decided`; P `mine.q` (rejected) | no |
| T4c | `RemoveOwnQuestion`, hidden or rejected | Q | Q `text`,`author.displayName` | no |
| T5 | `PresentQuestion`, `FinishQuestion` | C, O, Q | C `current`,`rev`; Q `status`,`presentedAt`/`finishedAt`; O `v`,`current`,`statusOf.q`; B `v`,`current`,`at` | yes |
| T5 | `SetSubmissions` (pause, close) | C, O | C `submissions`,`rev`; O `v`; B `v`,`submissions`,`at` | yes |
| T6 | `Live` | read-only tx: S, B, O, N tallies; happening header through the port | none | no |
| T6b | `List` | O | none | no |
| T6c | `Page` | read-only tx: O, page-k | none | no |

Roles (§B Roles): the caller passes `UserID`, the `SpaceID` its roles belong to, and those
Space roles. Space roles count only when `SpaceID` is the show's Space, so an owner of another
Space does not pass. Organiser = `owner`/`admin`. Host and moderator come from a
`ParticipantRoles` port (Calendarius has no `host`/`moderator` role yet: `participant_role.go`
lists participant, teacher, organizer, assistant); a moderator must also be a `contributor` of the
show's Space (D10). The host wires the port; tests use a fake.

## Choices accepted by the coordinator (listed as choices, not deviations)

- The show's `state` before payment is `scheduled` (the sheet never lists the values; its example
  is `"paid"`).
- On removal the display name is blanked (`""`); the text becomes "removed at the author's request".
- T6 reads the happening's title and time through the Calendarius contract port, outside the
  read-only transaction (the sheet puts them outside the version anyway).

## Deviations from the sheet's letter

1. **Shows per Space: not built.** See the PR's "Deviations for the owner" for the two options.
2. **T2 costs 2 reads, not the sheet's "1 read, 2 writes"** (cost deviation, accepted by the
   coordinator; no storage change). The tally is read before it is written, because T0 does not
   create the N tallies and dalgo's in-memory adapter has no increment. One more read per vote.
3. **T4c on a waiting question** (ruling of the coordinator): it does not bump and does not set
   `removedAt` (nothing public changed); it sets the question to `rejected`, decided by its author,
   so the question leaves the moderation queue and cannot be approved; and it sets the author's
   `mine.q` to `rejected` with a field update (no read of P), which frees the waiting place: T1
   counts a waiting place as a `pending` text whose `mine` status is still `pending`. The waiting
   text stays in `people/{u}.pending`, as the removal table says ("kept"). It is dropped with its
   `mine` entry when `mine` passes 50, so the person record stays bounded.
4. **T4c on a hidden or rejected question** does not bump: its entry has no public text (hidden) or
   it was never public (rejected). The sheet's T4c always raises `O.v`.
5. **Removal is never decided from the text, and bumps only on a public change.** The sheet
   defines no "removed" marker. T4c always scrubs the question record; it bumps (and sets
   `removedAt`, the stamp and the page markers) only when scrubbing changed the entry in `open` or
   its page. A repeated removal therefore changes nothing public and does not bump; no marker is
   stored.
6. **The one-a-second limit runs after each step's retry lookup**, inside the transaction, keyed by
   the request, so a retry returns the same answer and not "too fast". The sheet's T2 puts it before
   the transaction. Removal has no retry lookup, so its token names the call: a retry of the
   transaction passes, the same removal requested again within the second is "too fast".
7. **T0 checks that the happening exists** through the Calendarius port before its transaction
   (ruling of the coordinator; the sheet's T0 reads nothing). With no port it refuses.

## The one-a-second limit: where the sheet puts it

The sheet says "one action a second per person" (decision 4), "One person's actions | one a
second, staff commands included" (§A Limits), "Written by the person's own actions (at most one a
second)" (§A Person), and in T2 "Then the instance's share of the vote limit and u's one-a-second
limit apply". It never says where the limit is enforced and never asks for it across instances. So
it is kept in instance memory: **per instance, best effort**. The map is bounded (10,000 people;
entries older than a second are dropped when it is full, and when it is still full the action is
refused). With the deploy's 2 instances one person can act up to twice a second; Appendix P's race
table (row 11) leans on "Hides are limited to one a second per person". Owner question.

## T2 timing

- The instance's copy of C, S, O and the closed pages' IDs is at most 5 s old, counted from the
  start of its read, and the age is checked again after the copy is obtained (a slow read or a long
  wait answers "try again").
- One caller refreshes a show's copy; others wait on that refresh's channel. The cache's mutex
  guards the map only and is never held across a database read. A failed read answers "try again".
- The copy keeps statuses, the newest entries' IDs and the closed pages' IDs, no question text. It
  is bounded: at most 1,000 shows, an entry idle for 10 minutes is dropped, then the least recently
  used; an entry being refreshed is never dropped, and when refreshes hold every place a new show
  answers "try again" instead of growing the cache.
- The vote transaction is given 10 s.

## Tests

- `TestStepTable`: one subtest per Appendix T row this slice builds ("bumps" or "does not bump",
  stamp `v` = open `v`, `removedAt` set by T4b and T4c).
- `everyFault`: every step runs once per storage operation with that operation failing. The fault
  must come back, and **every record must be byte-identical to before the step**: show, controls,
  open, pages, stamp, claims, every question and person of the test, the tallies (and for T0 the
  stamp it would create). This kills "the stamp written in a second transaction".
- Labels taken from `open` vs the stamp: every step writes the stamp's `v` and `removedAt` with
  `open`'s, so in any state the steps can reach the two agree and no schedule tells them apart.
  `TestLive_LabelsComeFromOpenNotTheStamp` sets them apart by hand to pin the source S5 names.
- The reviewers' schedules: approving a question its author removed while waiting; a submit after
  that removal fits in the freed place; a question whose text is exactly the removal phrase is still
  removed; hiding the question on air is refused with `ErrOnlyApprovedHidden` and the show goes on.
- Fields a step does not know are kept: a field no struct knows is planted on every record, and
  every step must leave it byte for byte (a whole-record write after a read would drop it).
- Statement coverage 100%.

## Ambiguities in the sheet, and what I chose

1. **Question ID:** "`q` + 19 characters (20 bytes)" while every example starts `q_`. I write
   `q_` + 18 base62 characters of SHA-256(userID, NUL, requestID): 20 bytes.
2. **`mine`**: "50; older decided ones drop off", but `mine` is a map with no time. I drop decided
   entries in question-ID order when a 51st would be added. Owner question.
3. **Presenting while another question is on air:** not said. I refuse until it is finished.
   Owner question.
4. **Code claim `targetID`:** the example is `sp_k3v9q/hp_8Fz2L`. I write `{spaceID}/{happeningID}`.
5. **The stamp's `at`:** T3 lists it, T5 does not. I write `at` on every bump.
6. **T6c page answer:** whether hidden entries are listed is not said for pages (T6b drops them).
   I drop them from both.
7. **`pollSeconds` "never"** for ended and cancelled shows: I answer 0.
8. **T0 reads nothing in the sheet.** I read S first, so a retried create returns the same show,
   before the one-a-second limit and before drawing a code.
9. **A cancelled happening at T0:** the ruling asks for "exists"; a cancelled happening exists, so
   T0 accepts it. Owner question.
10. **A waiting question's `number`:** "`number` counts approvals from 1"; a waiting question has
    none, so it is stored as `null` (the sheet's form for unset values) until T3 sets it.
11. **The T4c removal of a waiting question** is stored as `rejected` with `decided.action`
    `reject` and `decided.by` the author: the sheet has no status for "withdrawn". Owner question.
    Answered 2026-11-15 (owner, option "A"): it is now stored as `withdrawn`; earlier ones stay
    `rejected` (docs/slice3-plan.md, D).

## Not built in this slice

T7 End and the count (Sheet E), going live, T8-T16, the charge (Sheet B's charge part), video
questions, AI text, the video room, caller queue, HTTP routes and hosting, Cloudflare caching,
per-instance `live` build periods and fallback, T6c's page memory copy, the instance's share of
the vote limit, visitor lookup limits and the 60 s code memory, indexes, security rules, the
QnAStage space record, the per-Space show limits, resuming a paused show (the sheet has pause
and close only), and hiding a question that is on air or finished (revision 13, "Also to ask").
