# Backend slice 3: plan

Date: 2026-11-15. Source of truth: `sneat-co/backstage` main `32e23bd6`,
`docs/amastage/STORAGE_SHEETS.md` **revision 14**, which records the owner's answers of 2026-11-15
marked "approved 2026-11-15, not built yet". This slice builds them. The conventions of
`docs/slice1-plan.md` and `docs/slice2-plan.md` hold: field updates only on existing records, the
prefix-path guard, a fault at every storage operation leaves every record byte-identical, unknown
fields are kept, retries are idempotent, roles are bound to the show's Space and checked again on
every attempt. "§X" names a part of the sheet. **Nothing here adds a record, field, path, value
or index.** Every path is already in `.firestore-collections.yaml`.

Not in this slice: HTTP handlers and anything in sneat-go, money and charge steps, video clips,
call-in and room steps (T8–T11), anonymous questions, subscribe, cancelling an unpaid show.

## A. Hardening owed from slice 2's final reviews

Both reviews of PR #5 (the coordinator's notes; `astra-as5-2.md`) found these before any HTTP
exposure.

| # | Finding | Fix | Test |
|---|---|---|---|
| A1 | A panic in the background count (or in the host's `CountFailed` hook) ends the server process: nothing recovers in that goroutine. | The count runs under a deferred `recover`; a panic becomes an ordinary count failure (`errCountPanicked`), kept for the 60 s back-off and reported to the hook. The hook runs under its own `recover`; a panicking hook is dropped (it cannot report itself). The flight's result is published (`done` closed) **before** the hook runs, so a slow or blocked hook no longer holds waiters (the reviewer's minor 4). | In-process: the scan panics, `Live` answers, the panic reaches the hook as an error, waiters are released; a panicking hook does not stop the next count. Child process: the test binary re-runs itself with a panicking scan and must exit 0 (before the fix it exits 2). |
| A2 | The failure back-off fails open when the failure memory is full: the 1,001st failure in a minute is not kept, so its show's next `live` build scans again. | When a failure cannot be kept, the instance remembers the time (`overflowAt`). For a minute after it, a `live` build starts no count for any show the memory does not hold. Fail closed: under that load (1,000 shows failing within a minute) the database is in trouble; `CountUsage`, the server's own entry point, still counts. Memory stays bounded. | A full memory: the next failure is not kept, and a `live` build for it (and for any show not kept) starts nothing until a minute has passed. |
| A3 | Nothing can stop or wait for running counts at shutdown. | `Facade.Shutdown(ctx)`: no new count starts (`Live` starts none, `CountUsage` answers `ErrTryAgain`); it waits for the running ones; when `ctx` ends first it cancels them (their base context) and returns `ctx.Err()`. | Waits for a held count; cancels on a cancelled `ctx`; nothing starts after it. |
| A4 | Surviving mutant: the retry's role re-check could use another level than the step's own (a host demoted to moderator between attempts would still present). | Each staff command builds one `staffCall` holding its level; the first check and every retry's check use that level, so they cannot differ. | A host who is also a Space contributor is demoted to moderator between two attempts: present, finish, pause, reopen, close and End refuse the retry; hide (a moderator step) still finishes. |
| A5 | Surviving mutant: `Live` starting a flight on every build after `usage` is set. | Unchanged code (`Live` already checks `usage`); the mutant is now killed. | After the count, a `live` build runs exactly one read-only transaction (its own), no count. |

## B. T4b hide, extended (approved 2026-11-15)

A moderator may hide a question in any public state: approved, on air (`presenting`), answered
(`finished`). A waiting question is not public: the action there stays "reject" (`ErrInvalidState`).
A hidden question answers its status (a repeat, no write).

Transaction (§T4b, Appendix T row "T4b hide"): reads `Q(q)`, `C` (the show not ended; which
question is on air), `P(author)`, `O`, `page-{k}` if q is on a closed page. Writes:

- `Q(q)`: `status` = hidden, `decided` (the record keeps its text for moderation);
- `P(author)`: `mine.q` = hidden;
- `O`: `statusOf.q` = h, the bump (`v` + 1, `removedAt` = new `v`), the entry stripped to
  `{id, n, hidden}` in `entries`, or in the closed page with `page.changedAt` and
  `O.pageChangedAt[k]` = new `v`;
- the stamp: `v`, `removedAt`, `at`;
- **if q is the question on air (`C.current` = q):** `C.current` = null and `C.rev` + 1, `O.current`
  = null, the stamp's `current` = null, all in the same transaction and the same single bump.

4–5 reads; 3–4 writes plus the stamp, 4–5 when q is on air (the sheet's count).

**Hide after End: owner answer 2026-11-15, sheet update pending.** The owner answered the sheet's
item 10 with "A": "hiding stays possible after the show ended — host or moderator can hide any
question from the ended show's public page; nothing else can change; the end-of-show numbers stay
as counted". So T4b reads `C` without the End check (every other staff step still refuses after
End) and works before and after the count, with the same strip, bump, `removedAt` and page markers
as during the show, so the public page drops the text within the same bound. The question on air at
End goes off air as above (`C.current`, `O.current`, the stamp's `current`). It writes nothing else:
not the show record (`usage`, `state`, `endedAt`), not the stamp's `state` or `submissions`, not the
controls' closed `submissions` and `voting`. A hidden question still counts as asked and approved
and its votes still count (the count reads keys, `O.nextNumber` and the tallies), so hiding before
the count, after it, or not at all gives the same `usage`, and a hide never restarts the count
(tests: `TestHide_AfterEnd`, `TestHide_AfterEndLeavesTheCountAsIs`). No new write shape: the
emulator scenario's hide on air covers it.

T5 refuses `present` and `finish` of a hidden question (`ErrInvalidState`) and writes nothing; after
hiding the one on air, nothing is on air, so a stale "finish" changes nothing.

`ErrOnlyApprovedHidden` is no longer returned; the exported name is kept (marked deprecated) so no
caller breaks.

## C. T5 controls (approved 2026-11-15)

- **Reopen.** `SetSubmissions` accepts `open` as well as `paused` and `closed`: open ⇄ paused any
  number of times; closed is final (`ErrInvalidState` for any change after it). Asking for the
  current state writes nothing. Reopen bumps exactly like pause: `C.submissions`, `C.rev` + 1,
  `O.v` + 1, the stamp's `v`, `at`, `submissions`.
- **Present over the one on air.** Presenting Y while X is on air finishes X and puts Y on air in
  one transaction with a single bump: reads `C`, `O`, `Q(Y)`, `Q(X)` (4 reads); writes `C`
  (`current` = Y, `rev` + 1), `O` (`current` = Y, `statusOf.X` = f, `statusOf.Y` = p, `v`), `Q(X)`
  (`finished`, `finishedAt`), `Q(Y)` (`presenting`, `presentedAt`) (4 writes) and the stamp (`v`,
  `at`, `current` = Y). If X's record is not `presenting` (no step leaves that state) the step
  refuses and writes nothing rather than guess. `ErrAnotherOnAir` is no longer returned (kept,
  deprecated).

## D. The author withdraws a waiting question (owner: erase at once)

Today (slice 1, deviation 3) the waiting text stays in `people/{u}.pending`. Now, in the same
transaction that withdraws it, the waiting text is **deleted** (`pending.q` deleted with a field
update, no read of `P`) and `mine.q` is set to `rejected`; the question record's text and name are
replaced as before (`text` = "removed at the author's request", `author.displayName` = "").

What is kept, and why it needs nothing new: `mine.q` keeps the fact that the person submitted q and
that it no longer waits. The 3-waiting limit counts waiting texts whose `mine` status is `pending`,
so a withdrawn question holds no place; the own list shows q with its status and no text. The
person record has no "withdrawn" value (its `mine` values are the question statuses: pending,
approved, rejected, hidden, presenting, finished), so a withdrawn question shows as `rejected`,
exactly as slice 1 stores it (decided by its author). Telling the two apart would need a new value;
it is an owner question, not built.

**Update: the status `withdrawn` (owner approval 2026-11-15, option "A").** The question statuses,
stored in `questions/{q}.status` and in `people/{u}.mine.q`, are now: `pending`, `approved`,
`rejected`, `withdrawn`, `hidden`, `presenting`, `finished`. T4c on a waiting question sets
`withdrawn` (status and `mine.q`); `decided` is still written as before (`by` the author,
`action` `reject`). A withdrawn question is treated as a rejected one everywhere else: never
public, not votable, not in the staff queue, holds no waiting place, counted as asked and not
approved; approve and reject answer its status and write nothing; hide, present and finish refuse
it (`invalid_state`). Questions withdrawn earlier stay stored as `rejected` (no migration). Only a
stored value is added: no record, field, path or index; `.firestore-collections.yaml` is unchanged.

**Sheet conflict.** The removal table of Appendix A says the person record's waiting texts are
"kept" during the show. The owner's answer relayed for this slice ("yes" to erasing at once) is not
yet in revision 14. The sheet needs that line changed; no path or field changes.

## E. Read: "my questions"

`MyQuestions(ctx, caller, show)` and `MyQuestionsByCode(ctx, caller, code)`: one read-only read of
`people/{caller}`, nothing written, nothing new stored. The answer lists every `mine` entry (ID,
status), in question-ID order (the record keeps no time for decided entries), and the waiting text
and its time only while the status is `pending`. A person with no record gets an empty list. Signed
in only (`ErrUnauthenticated`). The answer is the caller's own data, never another person's.

## F. Submit and vote by show code

`SubmitQuestionByCode` and `VoteByCode` take the public show code, resolve it on the server with
slice 2's `ResolveCode` (the 60 s code memory, unknown and retired codes `ErrShowNotFound`), then run
T1 and T2 unchanged: the same request ID idempotency, the 3-waiting limit, the one-a-second limit,
the vote's 5 s copy and 10 s deadline. Sign-in is checked before the code is looked up.

## Appendix T rows this slice adds to `TestStepTable`

| Row | Open | Stamp |
|---|---|---|
| T4b hide, on air | `v` + 1, `removedAt`, `current` = null | `v`, `removedAt`, `at`, `current` = null |
| T4b hide, finished | `v` + 1, `removedAt` | `v`, `removedAt`, `at` |
| T5 present over the one on air | `v` + 1 (once) | `v`, `at`, `current` = Y |
| T5 reopen | `v` + 1 | `v`, `at`, `submissions` = open |
| T4c withdraw a waiting question | none | none |
| T4b hide after End, and after the count | `v` + 1, `removedAt` | `v`, `removedAt`, `at`; `state` stays |

## Tests (written first for each item)

- Step table rows above; every new write shape under `everyFault` (a fault at each storage
  operation: the fault comes back and every record is byte-identical), under the unknown-field
  preservation test, under the transaction-retry admission test and under the role-removed-between-
  attempts test.
- Statement coverage 100% (CI gate, `-race`).
- Mutants: at least 20 on the new code, run by hand; killed and survived listed in the PR.
- The `emulatortest/` scenario gains pause, reopen, present over the one on air and hide on air; it
  runs once locally on the Firestore emulator (project `demo-amastage`).

## Owner questions

1. **Withdrawn shows as rejected.** When an author withdraws a waiting question, its text is now
   erased and their own list keeps the entry as `rejected`, the same as a moderator's rejection.
   Example: a viewer submits "Is the replay free?", withdraws it, reloads the page, and sees one
   entry marked "rejected" with no text. Is that acceptable, or should the list say "withdrawn"
   (a new value in the person record and the question record, which needs your approval)?
   **Answered 2026-11-15: option "A", the new value `withdrawn`** (built; see D).

## Not verified

- Production Firestore (the emulator run proves the adapter and the emulator only).
- A host hook that blocks forever still holds one goroutine per failed count (not a waiter or a
  count slot); `Shutdown` cancels counts but cannot stop a hook.
- `Shutdown` cancels a count's context; whether the Firestore client stops a running key scan at
  once is not measured.
