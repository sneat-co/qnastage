# Backend slice 1: plan

Source of truth: `sneat-co/backstage` main, `docs/askstage/STORAGE_SHEETS.md` (revision 12).
"§X" below names the part of that sheet. Nothing here adds a record, field, path or index.

## Package layout (`backend/`, after sourcer/bookius)

- `const4askstage` - extension ID, collection names, fixed IDs, limits (§A Limits).
- `dbo4askstage` - stored records: show, controls, open, page, question, person, vote tally, stamp.
- `dal4askstage` - keys: the show under the Calendarius happening, its sub-records, the stamp.
- `facade4askstage` - steps T0-T6c as functions over `dal.DB`; ports for roles and the happening.
  Tests run on `sneatcoretesting.NewMemoryDB()` (dalgo2memory, Firestore profile).

Happening key: `spaces/{space}/ext/calendarius/happenings/{h}` built from the Calendarius
contract constants (`sneat-ext-contracts/calendarius`); `calendarius/backend` is not imported
(the contract forbids it, and so does this repo's architecture check).

## Every stored field, and the sheet line that defines it

| Record (path) | Fields written | Sheet |
|---|---|---|
| show `…/happenings/{h}/ext/askstage` | `kind`, `settings.{visibility,callerSeconds,counters}`, `state`, `moves.count`, `callInsAired`, `code`, `stampID`, `createdBy`, `createdAt` | §B JSON, Appendix B |
| controls `…/ext/askstage/board/controls` | `submissions`, `voting`, `current`, `rev`, `endedAt` (null), `stampID` | §A Controls |
| open `…/board/open` | `v`, `removedAt`, `current`, `stampID`, `nextNumber`, `page`, `pageChangedAt`, `statusOf`, `entries[{id,n,text,name,at,hidden}]` | §A Open |
| page `…/board/page-{k}` | `entries` (same shape), `changedAt` | §A Page |
| question `…/questions/{q}` | `text`, `author.{userID,displayName}`, `status`, `number`, `submittedAt`, `decided.{by,at,action}`, `presentedAt`, `finishedAt` | §A Question |
| person `…/people/{u}` | `displayName`, `firstSeenAt`, `pending.{q}.{text,at}`, `mine.{q}`, `votes.{q}` | §A Person |
| tally `…/voteCounts/{n}` | `counts.{q}`, `total` | §A Vote tally |
| stamp `ext/askstage/showStamps/{stampID}` | `v`, `removedAt`, `at`, `state`, `submissions`, `current`, `mode` | §A Stamp, A8 |
| code claim `ext/askstage/slugNamespaces/show/claims/{code}` | the slugs package's own shape (`targetID`, `targetKind`, `claimedAt`, `claimedBy`) | §D, Appendix D |

Not written in slice 1: `callIn` (question, person), show `channel`, `level`, `terms`, `charge`,
`refund`, `room`, `stream`, `outcome`, `usage`, `sweepAt`, `happeningCheckedAt`; the space record.

## Facade functions: each transaction's reads and writes

All reads come before the first write; records are written whole after being read in the
same transaction, except the stamp, which is field-updated without a read (§T "Bump").

| Step | Function | Reads | Writes | Bumps |
|---|---|---|---|---|
| T0 | `CreateShow` | S (retry: returns it) | S, C, O(v=0), B(v=0), claim (insert) | creates at 0 |
| T1 | `SubmitQuestion` | Q (retry: returns it), C, P | Q (insert), P | no |
| T2 | `Vote` | (cache ≤5 s: C, S, O, closed pages) tx: P, tally n | P, tally n | no |
| T3 | `ApproveQuestion` | Q, C, P(author), O | Q, P, O, page-k on rollover, B | yes |
| T4 | `RejectQuestion` | Q, C, P(author) | Q, P | no |
| T4b | `HideQuestion` | Q, C, P(author), O, page-k if closed | Q, P, O, page-k, B (+removedAt) | yes |
| T4c | `RemoveOwnQuestion` | Q, O, page-k if closed | Q, O, page-k, B (+removedAt) | yes |
| T5 | `PresentQuestion`, `FinishQuestion` | C, O, Q | C, Q, O, B | yes |
| T5 | `SetSubmissions` (pause, close) | C, O | C, O, B | yes |
| T6 | `Live` | read-only tx: S, B, O, N tallies; happening header through the port | none | no |
| T6b | `List` | O | none | no |
| T6c | `Page` | read-only tx: O, page-k | none | no |

Roles (§B Roles): the caller passes `UserID` and its Space roles; organiser = `owner`/`admin`.
Host and moderator come from a `ParticipantRoles` port (Calendarius has no `host`/`moderator`
role yet: `participant_role.go` lists participant, teacher, organizer, assistant). The host
wires it; tests use a fake. One action a second per person is kept in instance memory (§A Limits,
nothing stored).

## Ambiguities in the sheet, and what I chose

1. **Shows per Space** ("At most 50 shows created per Space per day, and 20 not yet started"): no
   record, field or query in the sheet holds the count. Not built; see the PR's deviations.
2. **T2 "1 read, 2 writes"** adds 1 to a tally without reading it, but T0 does not create the
   tallies and dalgo's in-memory adapter does not apply `dal.Increment`. I read the tally in the
   vote's transaction (2 reads). Same records and fields; one read more per vote.
3. **The show's `state` at creation.** The sheet's example is `"paid"` and it never lists the
   values. I write `scheduled`, the stamp's word for a show not yet live. To confirm.
4. **Question ID:** "`q` + 19 characters (20 bytes)" while every example starts `q_`. I write
   `q_` + 18 base62 characters of SHA-256(userID, NUL, requestID): 20 bytes.
5. **`mine`**: "50; older decided ones drop off", but `mine` is a map with no order or time. I drop
   decided entries in question-ID order when a 51st would be added.
6. **Removal table:** "Person record: votes, waiting texts, own list - kept" while the question's
   text is replaced. T4c does not read P, so a waiting text stays in P.pending. To confirm.
7. **"Question text, display name … replaced by 'removed at the author's request'"**: I set the
   text to that phrase and clear the name, in the question, `open` and the page.
8. **Hiding the question on air:** the sheet does not say. Hide is allowed for approved,
   presenting and finished questions; `current` is left as it is.
9. **Presenting while another question is on air:** not said. I refuse until it is finished.
10. **Pause and close:** no step reopens submissions. I allow `paused` -> `open` (resume) as part of
    pause; `closed` is final.
11. **T6 reads "the happening" in its read-only transaction**, but AskStage may read Calendarius
    only through its contract. The header comes from a port, outside the transaction; the
    sheet puts the title and time outside the version anyway.
12. **Code claim `targetID`:** the example is `sp_k3v9q/hp_8Fz2L`. I write `{spaceID}/{happeningID}`.
13. **The stamp's `at`:** T3 lists it, T5 does not. I write `at` on every bump.
14. **T6c page answer:** whether hidden entries are listed is not said for pages (T6b drops them).
    I drop them from both.
15. **`pollSeconds` "never"** for ended and cancelled shows: I answer 0.
16. **T0 reads nothing in the sheet.** I read S first, so a retried create returns the same show.
17. **Moderators "must also be a contributor of the Space (D10)"**: checked from the caller's Space
    roles (`contributor`, or owner/admin).

## Not built in this slice

T7 End and the count (Sheet E), going live, T8-T16, the charge (Sheet B's charge part), video
questions, AI text, the video room, caller queue, HTTP routes and hosting, Cloudflare caching,
per-instance `live` build periods and fallback, T6c's page memory copy, the instance's share of
the vote limit, visitor lookup limits and the 60 s code memory, indexes, security rules, and
the AskStage space record.
