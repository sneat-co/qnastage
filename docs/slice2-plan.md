# Backend slice 2: plan

Date: 2026-11-15. Source of truth: `sneat-co/backstage` main, `docs/askstage/STORAGE_SHEETS.md`
(revision 13, approvals of 2026-11-14), as in slice 1 (`docs/slice1-plan.md`, whose conventions
hold here: field updates only on existing records, the prefix-path guard, a fault at every storage
operation leaves every record byte-identical, idempotent retries, roles bound to the show's Space).
"§X" names a part of that sheet. **Nothing here adds a record, field, path or index.** Every path
this slice reads or writes is already in `.firestore-collections.yaml`; the slice adds two
keys-only queries, on `…/questions` and `…/people`, both listed collections.

## 1. The one-a-second limit and a transaction's own retry (fix from the slice 1 review)

**The fault.** The limiter keeps one entry per person (the last admitted action and its token).
A step calls it inside its transaction, and Firestore runs the transaction function again when a
record it read changed. Example, a removal: call A is admitted at t = 0 s; another removal of the
same question by the same author (call B) is admitted at t = 1.1 s, which replaces A's entry; A's
transaction is retried at t = 1.2 s, its token differs from B's, and A is refused "too fast",
though it was admitted.

**Every other step has the same pattern**, because every token names only the request, and any
other action admitted in between replaces the entry: T0 (also across its code-clash loop, which
runs a new transaction per code), T1, T2, T3, T4, T4b, T4c, T5 present, finish, pause and close,
and the new T7. The count (below) is the server's and has no person, so no limit.

**The fix.** Each call keeps an `admission`: once the limiter admits the call, its later
transaction attempts skip the limiter. Everything else is re-checked on every attempt: the role
check before the transaction is the caller's and does not change between attempts, and every
check inside the transaction (the author of T4c, the question's state, the show not ended) runs
again on each attempt. Tests first: a database wrapper runs each step's transaction once,
discards it as a contention retry would, runs a second action of the same person 1.1 s later, and
then retries at 1.2 s. Before the fix every step's retry is refused; after it, every step finishes.

## 2. The steps after T6c

| Step (Appendix T) | In this slice? | Why |
|---|---|---|
| T7 End | **yes** | no money, no video |
| The count (Appendix E, Sheet E) | **yes** | no money, no video |
| T6's count trigger (a `live` build from 60 s after End that finds no `usage` counts first) | **yes** | part of T6 and Appendix E step 5 |
| T7 "by the server by rule" | no | the rules that end a show are host absence (D4, from the video room's join records) and the hourly check (T14); neither is built |
| The 5-minute sweep's count, and the host's summary | no | the sweep is a scheduled task (no scheduler, no HTTP in this slice); the summary has no step in the sheet. Both can call `CountUsage` when built |
| Removal requests that wait for the count (Appendix E step 6; Appendix A removal table, "after usage is counted") | no | no step in the sheet, and nothing stored says which requests wait. Owner question 4 |
| T8 prompt, T9 accept, T10 off air, T11 remove a person | no | the video room (Sheet C); its Meetingus layout is not built, and it waits for decision B (U8), U5 and the room questions |
| T12 refund decision | no | money: waits for the Paymentus direct-charge work |
| T13 a Paymentus message | no | money |
| T14 hourly check | no | its cancel path sets the refund decision (money); its move bookkeeping re-plans the no-start deadline (D15, money) and needs a scheduler |
| T15 stream confirmed | no | the video provider (U9) |
| T16 answer "paid" | no | money |
| Going live | no | not designed in the sheet (U9) |
| Video questions (clips) | no | not approved (`VIDEO_QUESTIONS_SHEET.md` is a proposal) |

### T7 `EndShow` (roles: host or organiser)

One transaction reads S, C and O. If C has `endedAt`, the show has ended: it returns S and writes
nothing (a retry or a repeat; no limit). A cancelled show is refused. Otherwise, after the
one-a-second limit:

- C: `submissions` = closed, `voting` = closed, `endedAt` = now (field updates);
- S: `state` = ended, `endedAt` = now (field updates);
- bump: O `v` + 1; the stamp `v`, `at`, `state` = ending, `submissions` = closed.

After it, T1, T3, T4, T4b and T5 refuse (they read C in their own transaction, slice 1), votes stop
within 5 s (the copy of T2 reads C and S), and T4c still works (it reads no C). T7 does not raise
`controls.rev` (the sheet lists only submissions, voting and `endedAt`). A question on air stays
`presenting` with `O.current` set; the count clears `O.current`.

### The count, `CountUsage` (the server)

Appendix E, Sheet E. It refuses a show that has not ended, and before 60 s after End
(`ErrCountNotDue`). `usage` is written once: a count that finds it set returns it unchanged.

1. A read-only transaction reads S (set, not ended or not due: answer at once) and counts the
   question records and the person records with keys-only queries.
2. One read-write transaction reads S again (another count may have written it), O and the N
   tallies, and writes:
   - S `usage` = {`questions`, `approved` = `O.nextNumber − 1`, `votes` = the sum of the tallies'
     `total`, `callIns` = `S.callInsAired`, `participants`};
   - bump: O `v` + 1 and `current` = null; the stamp `v`, `at`, `state` = ended, `current` = null.

Questions and people cannot change between the two transactions: from End no question is
submitted (T1 reads C) and a person record is created only by T1 or a vote, and votes stop 5 s
after End (the count waits 60 s). T4c changes a question record, never adds one.

**Cost deviation (owner question 2).** The sheet prices the count at N + 45 reads, which is
Firestore's count aggregation (one read per 1,000 index entries). `dalgo2firestore` v0.11.0 does
not run aggregation queries ("not supported by dalgo2firestore", `reader.go`), so the two counts
read every key: one read per question and per person. At the sheet's sizes: 60 + 150 = 210 reads
($0.0001) at the typical pilot, 1,300 ($0.0008) at the large pilot, 35,000 ($0.021) at the design
case, once per show.

### T6 and the count

`Live` reads as in slice 1. When that read shows an ended show with no `usage` and 60 s have
passed since End, it makes the count first and then builds its answer from records read after it
(Appendix E step 5; T6). An error of the count is the answer's error.

### Every bump and stamp rule of Appendix T

| Row | Open | Stamp | Test |
|---|---|---|---|
| T7 End | `v` + 1 | `v` = O.v, `at`, `state` = ending, `submissions` = closed | step table, T7 tests |
| The count | `v` + 1, `current` = null | `v` = O.v, `at`, `state` = ended, `current` = null | step table, count tests |
| T4c after End and after the count | `v` + 1, `removedAt` | `v`, `removedAt`, `at`; `state` stays | step table |
| T7 repeated, count repeated | none | none | idempotence tests |

**Reading (owner question 3).** Appendix A says that after the show the stamp "holds only `v`,
`at`, `state` and `mode`". But rule S5 says every answer of any kind, the stamp included, carries
`v` and `removedAt`, and T4c after End writes `removedAt` to the stamp. I keep `removedAt` and
`submissions` (closed) on the stamp; the count clears only `current`.

## 3. The read side for the public page (facade functions, no HTTP)

Slice 1 built T6 `Live`, T6b `List` and T6c `Page`. This slice keeps their answers and adds what
the routes of Appendix P need:

- **By code.** `LiveByCode(code)`, `ListByCode(code, V)` and `PageByCode(code, k, V)` resolve the
  show code first (Sheet D) and then answer as `Live`, `List` and `Page`. An unknown or retired
  code answers `ErrShowNotFound` (the route's 404).
- **The 60 s code memory** (Appendix D: "A found code is kept in the instance's memory for 60 s.
  Unknown codes are not remembered"). Instance memory, nothing stored. Bounded at 10,000 codes:
  when full, expired entries are dropped, and if it is still full the code is answered without
  being kept. A retired code is answered for at most 60 s more by an instance that kept it, which
  the sheet accepts.
- **The count trigger in `Live`** (section 2).

What every answer carries (rules S1–S5):

| Answer | Built from | Labels | "Not yet" | Not found |
|---|---|---|---|---|
| `LiveAnswer` (T6) | one read-only transaction: S, the stamp, O, the N tallies | `v`, `removedAt` of O from that read | never | `ErrShowNotFound` |
| `ListAnswer` (T6b, S2) | one read of O | `v`, `removedAt` of that read | `NotYet` when O.v < V, with both labels | `ErrShowNotFound` |
| `PageAnswer` (T6c, S3) | O and page k in one read-only transaction | `v`, `removedAt` of O from that read | `NotYet` when O.v < V, with both labels | `NotFound` (k not a closed page), with both labels; `ErrShowNotFound` |

No answer carries question text except the list and a page; hidden entries are left out of both;
counts leave out hidden questions; a `ListAnswer` is serialized in a fixed order (struct fields,
sorted map keys), so two servers give the same bytes for the same W.

**What the HTTP layer must add** (none of it is in this slice):

- the three `GET` routes of Appendix P under `/v0/askstage/board/{code}/…`, mapping
  `ErrShowNotFound` and `PageAnswer.NotFound` to 404, `ErrBadRequest` to 400, `ErrTryAgain` and
  other errors to 503;
- cache headers: `list/{V}` and page answers `Cache-Control` for 60 s at Cloudflare and
  `no-store` for browsers; "not yet" answers not cached; 404 for an unknown code kept 60 s;
  `live` kept by Cloudflare for the period of its state (5 s live and ending, 60 s in the last
  hour, 5 minutes before that, after the count and for cancelled shows) with `max-age=0` for
  browsers; the "not modified" tag on `live` (computed without `asOf`, `asOf` sent in a header);
- T6's build periods per instance (at most one build per period, waiting requests share it). This
  one matters for cost: without it, every `live` request reaching the server in the moments after
  End + 60 s starts its own count, and each count reads every question and person key until the
  first one commits (the others then find `usage` and stop). With it, an instance counts once;
- T6's 60 s fallback to the last `live` answer, the instance's page copy keyed by `changedAt`
  (optional in T6c), and the per-visitor lookup limits (60 a minute, 20 unknown codes an hour),
  which need the visitor's address;
- sign-in and the Space roles for the staff commands.

## 4. Firestore emulator test

A separate Go module, `emulatortest/` at the repository root, so the backend module keeps no
storage driver (its `storage-driver-boundary` check). It pins the adapter sneat-go runs
(`dalgo2firestore` v0.11.0, and sneat-go's fork of the Firestore client) and refers to the backend
through a `replace`. Its tests have the build tag `emulator` and refuse to start unless
`FIRESTORE_EMULATOR_HOST` names a local address; the project ID is `demo-askstage` (a `demo-`
project never reaches a real one). No credentials. The repository's CI has no emulator, so it is
not run in CI. The command, run locally once for this slice:

```sh
cd emulatortest
firebase emulators:exec --only firestore --project demo-askstage \
  'go test -tags emulator -count=1 ./...'
```

What it proves:

1. **A code clash inside the create-show transaction.** A transactional insert is only queued; the
   clash surfaces when the transaction commits. The test creates a show, then a second show whose
   first drawn code (and, in a second case, whose first stamp ID) is the first show's. The commit
   must fail with "already exists" (`record.IsAlreadyExists`), `CreateShow` must retry with a new
   code and stamp ID, and the first show's claim and stamp must be unchanged.
2. **Field-path updates on maps behave as on the in-memory database.** One scenario runs on the
   emulator and on the in-memory database with the same clock and random bytes: submits
   (`pending.q`, `mine.q`), approvals (`pending.q` deleted, `statusOf.q`, a page rollover with
   `pageChangedAt.0`), votes (`votes.q`, `counts.q`, `total`), a hide, a removal, End and the
   count (the keys-only queries). Every record must come out the same on both.

## Owner questions (also in the PR)

1. **End before going live.** Going live is not designed yet, so every show is "scheduled" and
   End accepts it. Example: a host presses End at 17:55 for an 18:00 show that never started; the
   show ends and its usage is counted. Should End refuse a show that never went live (and leave
   only cancelling)?
2. **The count's cost.** The database adapter cannot count records, so the count reads every
   question and person once: about 35,000 reads ($0.02) at the largest show, not the sheet's
   about 245. Accept for now, or wait for the adapter to gain a count?
3. **The stamp after the show.** Appendix A says it then holds only `v`, `at`, `state` and
   `mode`; rule S5 says every answer carries `removedAt` too. I keep `removedAt` and `submissions`
   and clear only `current`. Example: after the count the stamp reads
   `{v: 52, removedAt: 40, state: "ended", submissions: "closed", current: null, mode: "listen"}`.
   Is that right?
4. **Removal after the count.** The removal table says that after usage is counted
   `author.userID` becomes "erased" and the person record is deleted, and Appendix E says removal
   requests that wait for the count are then carried out. No step says which requests wait, and
   nothing is stored to tell. Example: an author removes their question during the show; after the
   count, should their user ID on that question be replaced by "erased", and should their whole
   person record (their votes on other questions too) be deleted? Not built: today the count
   changes no question or person.

## Not verified

- The emulator run proves the adapter and the emulator, not production Firestore (contention,
  latency, the read-only option in the real service).
- The emulator comparison shows the two databases agree on the updates the steps make. It is not
  a guard against every wrong update: a mutant that wrote `votes.q` as one dotted field name
  instead of a field path passed, because both databases read the dots the same way.
- Concurrent counts of one show (several instances, or several `live` requests at once) are safe
  (the read-write transaction writes `usage` once), but each pays the key reads; tested only in
  sequence (`TestCountUsage_AnotherCountWroteFirst`).
- Everything the sheet marks TARGET or leaves to the load test (U3).
