# Backend slice 2: plan

Date: 2026-11-15. Source of truth: `sneat-co/backstage` main, `docs/qnastage/STORAGE_SHEETS.md`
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
transaction attempts skip the limiter, **and only the limiter**. Everything else is evaluated on
every attempt:

- **The role.** A Calendarius role can be removed between two attempts (the review of #5 did it
  for present, End and hide, and each retry committed). The role is checked just before the
  transaction, as Appendix T says, and checked again at the start of every later attempt, before
  the attempt reads or writes anything. A role removed in between refuses the retry with
  `ErrForbidden`, and nothing is written. This covers every staff step with a Calendarius role:
  T3, T4, T4b, T5 present, finish, pause and close, and T7. T0 needs the Space's owner or admin
  role, which comes with the caller's sign-in and is the same on every attempt of one call, so
  there is nothing to check again. T1, T2 and T4c need no role (T4c's author check is inside the
  transaction).
- **Every check inside the transaction** (the author of T4c, the question's state, the show not
  ended) runs again on each attempt. Tests first: a database wrapper runs each step's transaction once,
discards it as a contention retry would, runs a second action of the same person 1.1 s later, and
then retries at 1.2 s. Before the fix every step's retry is refused; after it, every step finishes.
A second test removes the caller's role between the two attempts of each staff step: the retry is
refused, the role is checked twice, and every record is unchanged.

## 2. The steps after T6c

| Step (Appendix T) | In this slice? | Why |
|---|---|---|
| T7 End | **yes** | no money, no video |
| The count (Appendix E, Sheet E) | **yes** | no money, no video |
| T6's count trigger (a `live` build from 60 s after End that finds no `usage` starts the count) | **yes** | part of T6 and Appendix E step 5; runs in the background, once per show per instance (below) |
| Cancelling before the start (the owner, 2026-11-15: "it should be cancel instead of end before show start") | no | the sheet cancels only in money steps (T13, T14, T16: state cancelled plus the refund decision of T12). Cancelling an unpaid show is not described. Owner question 1 |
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
nothing (a retry or a repeat; no limit). That check comes first, so a retry never writes. A
cancelled show is refused as before (`ErrInvalidState`). **Any other show whose `state` is not
`live` is refused with its own error, `ErrShowNotStarted`**, so a page can offer cancelling
instead: the owner answered (2026-11-15) that before the show starts it is cancelled, not ended. The value `live` comes from the sheet's bump table ("Going live (U9, not yet designed)
| `state` = `live`") and Appendix A (the stamp's `state` is "the public form of the show's state":
`scheduled`, `live`, `ending`, `ended`, `cancelled`); the sheet does not list the show record's own
states (owner question 2). **Nothing in production reaches End yet**: going live is not designed (U9), so no step writes
`live`; the tests and the emulator scenario set S `state` = live directly and end a started show.
Otherwise, after the one-a-second limit:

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

Between the two transactions no question can be added (T1 reads C) and T4c changes a question
record, never adds one. A person record is created only by T1 or a vote, and a vote is the one
write that could land in between. If one did, it would be half counted: in `usage.votes` (the
tallies are read in the second transaction) but its voter missing from `participants` (read in
the first). **The count is correct only because of the vote's timing**, which nothing else
enforces: a vote is checked against a copy of the controls at most 5 s old and its transaction is
given a 10 s deadline, so a vote whose copy was read before End cannot commit later than about
End + 15 s (plus the commit's network time if it is in flight at the deadline), and the count may
start only at End + 60 s. `TestVote_ALateVoteCannotLandAfterTheCountStarts` pins that ordering:
the constants (5 s + 10 s < 60 s), the latest late vote accepted, its transaction's deadline, and
the next vote refused. Changing either vote limit, or the 60 s wait, fails that test.

**Cost deviation (owner question 3).** The sheet prices the count at N + 45 reads, which is
Firestore's count aggregation (one read per 1,000 index entries). `dalgo2firestore` v0.11.0 does
not run aggregation queries ("not supported by dalgo2firestore", `reader.go`), so the two counts
read every key: one read per question and per person. At the sheet's sizes: 60 + 150 = 210 reads
($0.0001) at the typical pilot, 1,300 ($0.0008) at the large pilot, 35,000 ($0.021) at the design
case, per count. An instance runs at most one count of a show at a time (section "T6 and the
count"), so a show is counted once per instance that serves its `live` page at End + 60 s, plus
one more per minute on an instance whose count failed.

### T6 and the count: once per show per instance, in the background (after review)

`Live` reads as in slice 1. When that read shows an ended show with no `usage` and 60 s have
passed since End, it **starts** the count and answers from what it read (state "ending"); it does
not wait. The page keeps asking every 5 s while the state is "ending" (Appendix P), and the first
build after the count has committed answers "ended". **Deviation from T6's wording** ("makes the
count first, then builds"): the first review found that concurrent `live` requests each ran the
full key scan on their own request path. Now:

- **Single flight.** An instance runs at most one count per show at a time; every `live` build and
  every `CountUsage` call in that instance joins the running one. The count re-reads `usage` in
  both of its transactions, so a count started after another wrote `usage` reads one record and
  stops.
- **Off the request.** The count runs in its own goroutine with its own deadline (2 minutes), not
  the caller's context. `CountUsage` (for the sweep and the summary, when built) waits for the
  running count; its context bounds only the wait.
- **Failures.** A failed count is reported to `Options.CountFailed` (the host logs it) and a
  `live` build does not start another for 60 s on that instance; `CountUsage` may. A refusal (not
  ended, not due) is an answer, not a failure.
- **Bounded.** At most 1,000 shows counting at once and 1,000 remembered failures per instance;
  when full, `live` starts nothing and `CountUsage` answers `ErrTryAgain`.
- **Test.** Twenty concurrent `Live` calls, with the scan held until all of them have answered:
  every one answers "ending" at once, a `CountUsage` joins, and the queries counted are exactly two
  (questions and people: one count); a later `CountUsage` finds `usage` and scans nothing. Real
  goroutines; the race detector does not run locally (no C compiler on the VM), and CI's coverage
  job now runs every backend test with `-race`.

**What remains: duplication across instances.** Each server instance still counts on its own; two
instances can each read every key once. Only the read-write transaction makes sure `usage` is
written once. Sharing the count across instances needs the scheduler or the HTTP slice (the
5-minute sweep counting ahead of the first `live` build, or a lease); it is not in this slice.

### Every bump and stamp rule of Appendix T

| Row | Open | Stamp | Test |
|---|---|---|---|
| T7 End | `v` + 1 | `v` = O.v, `at`, `state` = ending, `submissions` = closed | step table, T7 tests |
| The count | `v` + 1, `current` = null | `v` = O.v, `at`, `state` = ended, `current` = null | step table, count tests |
| T4c after End and after the count | `v` + 1, `removedAt` | `v`, `removedAt`, `at`; `state` stays | step table |
| T7 repeated, count repeated | none | none | idempotence tests |

**Sheet erratum for Appendix A** (the coordinator corrects the sheet): "after the show the stamp
holds only `v`, `at`, `state` and `mode`" conflicts with S5 and Appendix E; the stamp keeps
`removedAt` and `submissions`, and the count clears only `current`, as built.

## 3. The read side for the public page (facade functions, no HTTP)

Slice 1 built T6 `Live`, T6b `List` and T6c `Page`. This slice keeps their answers and adds what
the routes of Appendix P need:

- **By code.** `LiveByCode(code)`, `ListByCode(code, V)` and `PageByCode(code, k, V)` resolve the
  show code first (Sheet D) and then answer as `Live`, `List` and `Page`. An unknown or retired
  code answers `ErrShowNotFound` (the route's 404).
- **The 60 s code memory** (Appendix D: "A found code is kept in the instance's memory for 60 s.
  Unknown codes are not remembered"). Instance memory, nothing stored. Bounded at 10,000 codes:
  when full, expired entries are dropped, and if it is still full the code is answered without
  being kept. **The 60 s run from when the read began** (after review), not from its answer: a
  read that found the code claimed, overlapped its retirement and answered late keeps the code
  only until 60 s after it began; a read that took 60 s keeps nothing; an older read finishing
  after a newer one does not move the start back. So a retired code is answered for at most 60 s
  after the last read that found it claimed, which the sheet accepts.
- **The count trigger in `Live`** (section 2): in the background, once per show per instance.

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

- the three `GET` routes of Appendix P under `/v0/qnastage/board/{code}/…`, mapping
  `ErrShowNotFound` and `PageAnswer.NotFound` to 404, `ErrBadRequest` to 400, `ErrTryAgain` and
  other errors to 503;
- cache headers: `list/{V}` and page answers `Cache-Control` for 60 s at Cloudflare and
  `no-store` for browsers; "not yet" answers not cached; 404 for an unknown code kept 60 s;
  `live` kept by Cloudflare for the period of its state (5 s live and ending, 60 s in the last
  hour, 5 minutes before that, after the count and for cancelled shows) with `max-age=0` for
  browsers; the "not modified" tag on `live` (computed without `asOf`, `asOf` sent in a header);
- T6's build periods per instance (at most one build per period, waiting requests share it). The
  count no longer depends on it (it runs once per show per instance, section 2), but each build
  is still one read-only transaction of S, the stamp, O and the N tallies;
- a call to the facade's wait for running counts on shutdown, and the `CountFailed` log;
- T6's 60 s fallback to the last `live` answer, the instance's page copy keyed by `changedAt`
  (optional in T6c), and the per-visitor lookup limits (60 a minute, 20 unknown codes an hour),
  which need the visitor's address;
- sign-in and the Space roles for the staff commands, and for End's `ErrShowNotStarted` a reply
  the page can turn into "cancel instead" (once a cancel step exists, owner question 1).

## 4. Firestore emulator test

A separate Go module, `emulatortest/` at the repository root, so the backend module keeps no
storage driver (its `storage-driver-boundary` check). It pins the adapter sneat-go runs
(`dalgo2firestore` v0.11.0, and sneat-go's fork of the Firestore client) and refers to the backend
through a `replace`. Its tests have the build tag `emulator` and refuse to start unless
`FIRESTORE_EMULATOR_HOST` names a local address; the project ID is `demo-qnastage` (a `demo-`
project never reaches a real one). No credentials. The repository's CI has no emulator, so it is
not run in CI. The command, run locally once for this slice:

```sh
cd emulatortest
firebase emulators:exec --only firestore --project demo-qnastage \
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

## Asked by the owner, not built: keep a running count instead of the scan

The owner asked (2026-11-15): "Can we count and store the count on change?" **Not built**: it adds
stored fields, which need his approval. The comparison, for his decision:

- `approved`, `callIns` and `votes` are already kept as things change (`O.nextNumber`,
  `S.callInsAired`, the tallies' `total`). Only `questions` and `participants` need the scan.
- **The proposal.** Two counter fields, `questions` and `people`, on one of the N tallies
  (`voteCounts/{n}`, picked at random like a vote), so no single record takes every write. T1 adds
  1 to `questions` (+1 read, +1 write on every submit); a step that creates a person record adds 1
  to `people` (no extra write on T2, which already writes a tally; +1 read and +1 write on a first
  submit).
- **Cost.** The count would read about 2 + N records instead of every key (about 202 instead of
  35,000 at the design case), saving about $0.021 per show; submits would cost about $0.012 more
  and first-time askers up to $0.072 more at the design case. It also makes T1's transaction
  touch one more contended record.
- **Recommendation: keep the scan.** It is cheaper at every size the sheet prices, adds nothing to
  the hot path, and writes no new field. **Alternative:** add count aggregation to
  `dalgo2firestore` (Firestore's count costs one read per 1,000 keys, the sheet's N + 45), which
  removes the deviation without any stored change. The owner has the comparison and has not
  decided.

## Owner questions (also in the PR)

1. **Cancelling an unpaid show before the start.** You answered that before the start a show is
   cancelled, not ended, so End now refuses a show that has not gone live. The sheet cancels only
   in the money steps (a Paymentus message, the hourly check, answering "paid"), each with a
   refund decision. Example: an organiser creates an 18:00 show, never pays, and at 17:30 wants it
   gone. Should a cancel step exist for that show, written as: show `state` = cancelled,
   submissions closed, the code retired, the stamp `state` = cancelled, and no refund? Not built.
2. **The list of show states.** The sheet names no values for the show record's `state`. The code
   writes `scheduled` (slice 1, before payment), `ended` (End) and checks `cancelled`; End needs
   `live`, which nothing writes until going live is designed. Example: is the list `scheduled`,
   `live`, `ended`, `cancelled`, or are there more (for example a paid but not yet started show)?
3. **The count's cost.** The database adapter cannot count records, so a count reads every
   question and person key once: about 35,000 reads ($0.02) per count at the largest show, not
   the sheet's about 245. An instance runs at most one count of a show at a time, so a show is
   counted about once per server instance serving it at End + 60 s (two instances: about 70,000
   reads, $0.04). Accept for now, or wait for the adapter to gain a count?
4. **Removal after the count.** The removal table says that after usage is counted
   `author.userID` becomes "erased" and the person record is deleted, and Appendix E says removal
   requests that wait for the count are then carried out. No step says which requests wait, and
   nothing is stored to tell. Example: an author removes their question during the show; after the
   count, should their user ID on that question be replaced by "erased", and should their whole
   person record (their votes on other questions too) be deleted? Not built: until it is
   answered, person records and `author.userID` are kept after the count, which the removal
   table says go.

## Not verified

- The emulator run proves the adapter and the emulator, not production Firestore (contention,
  latency, the read-only option in the real service).
- The emulator comparison shows the two databases agree on the updates the steps make. It is not
  a guard against every wrong update: a mutant that wrote `votes.q` as one dotted field name
  instead of a field path passed, because both databases read the dots the same way (the review
  of #5 found it equivalent for the current ID alphabet: the Go client splits a dotted path into
  the same field path).
- The vote's 10 s deadline is the client's. A commit in flight at the deadline may still be
  applied by Firestore a little later; the 45 s margin to the count covers that, but it is not
  measured.
- A read-only keys-only scan of 35,000 documents on production Firestore (its limits and
  duration within the count's 2-minute deadline).
- Counts on several instances at once are safe (the read-write transaction writes `usage` once)
  but each pays the key reads; that is tested only by interleaving
  (`TestCountUsage_AnotherCountWroteFirst`), not with real instances. Concurrency within one
  instance is tested with real goroutines, under the race detector in CI only.
- The fault tests fail each storage call; they do not fail a query's iterator part-way or a commit
  whose result is unknown.
- Everything the sheet marks TARGET or leaves to the load test (U3).
