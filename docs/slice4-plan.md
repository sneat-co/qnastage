# Backend slice 4: plan (the HTTP layer)

Date: 2026-11-15. Source of truth: `sneat-co/backstage` main, `docs/amastage/STORAGE_SHEETS.md`
**revision 14** (Appendix P for routes and caching, Appendix T for the steps, Appendix A for limits),
the owner's answers of 2026-11-15 built in slice 3, and the frontend contracts written against the
sheet: `libs/extensions/amastage/runtime/src/lib/audience/audience-source.ts`,
`board/board-answers.ts`, `board/labelled-error.ts` (PR #6) and `host/host-source.ts` (PR #8, the
host lane's report). The conventions of `docs/slice1-plan.md` … `docs/slice3-plan.md` hold.
**Nothing here adds a record, field, path, value or index.**

**A show is named by its public code only.** The owner has decided that the show record will stand
on its own instead of under the calendar entry (layout in review, not approved). No route, body or
answer carries a Space ID or a happening ID; every handler calls a by-code facade function, so the
later path change touches the facade, not the HTTP contract.

Not in this slice: anything in sneat-go, money and charges, video clips, call-in and the room,
anonymous (guest) submit, subscribe, planning / publish / cancel / start steps, the path change.

## 1. The pattern (studied read-only, origin/main)

- `calendarius/backend/calendariusext` and `remindius/backend/remindiusext`: the product's
  `Extension()` returns `extension.NewExtension(id, extension.RegisterRoutes(api4X.RegisterHttpRoutes))`;
  sneat-go lists the extension in `pkg/sneatmain/sneat_main.go` and mounts every `handle(method,
  path, handler)` on its httprouter (`sneat-go-host/httphost.NewHandle`, which also checks the
  origin and sets `Access-Control-Allow-Origin`).
- Paths with parameters: `sneat-go/pkg/modules/eventius/module.go` registers one catch-all per
  method (`/v0/api4eventius/*path`) and lets its own Go `http.ServeMux` match the full path, so
  `r.PathValue` works. AMAStage does the same: `GET` and `POST` on `/v0/amastage/*path`.
- Sign-in: `apicore.VerifyRequest` (origin, then the host's `apicore.GetAuthTokenFromHttpRequest`)
  puts the verified token in the context; the user ID is `sneatauth.AuthTokenFromContext(ctx).UID`.
  Nothing in a body names the caller.
- A long-lived facade per instance (the one-a-second limiter, the 60 s code memory, the vote copy
  and the count flights are instance memory): built once, on the first request, from
  `facade.GetSneatDB` (as `sneat-go/pkg/modules/bookius/bookiusext` builds its handler lazily).

Package `api4amastage` holds the routes, decoding, the error table and the cache headers.
`amastageext.Extension(options...)` registers them and takes the host's ports as options;
`amastageext.Shutdown(ctx)` calls the facade's `Shutdown`.

## 2. Routes

All under `/v0/`. "Code" is the 6-character show code (Sheet D).

| Method | Path | Sign-in | Facade | Cache headers |
|---|---|---|---|---|
| GET | `amastage/board/{code}/live` | none | `LiveByCode` | `Cache-Control: public, max-age=0`; `CDN-Cache-Control: public, max-age=N`, N = 5 (live, ending), 60 (scheduled, from 1 h before the start), 300 (scheduled earlier, ended, cancelled); `ETag` of the answer without `asOf`; `X-Amastage-As-Of` |
| GET | `amastage/board/{code}/list/{V}` | none | `ListByCode` | `Cache-Control: no-store`; `CDN-Cache-Control: public, max-age=60`; "not yet": `no-store` only |
| GET | `amastage/board/{code}/page/{k}/{V}` | none | `PageByCode` | as list; k not a closed page: 404 with both labels, kept 60 s |
| POST | `amastage/submit_question` | yes | `SubmitQuestionByCode` | `private, no-store` |
| POST | `amastage/vote` | yes | `VoteByCode` | `private, no-store` |
| POST | `amastage/withdraw_question` | yes | `RemoveOwnQuestionByCode` (new wrapper) | `private, no-store` |
| GET | `amastage/my_questions?code=` | yes | `MyQuestionsByCode` | `private, no-store` (the author-only exception, below) |
| GET | `amastage/host/{code}/board` | moderator+ | `HostBoardByCode` (new read) | `private, no-store` |
| POST | `amastage/approve_question` | moderator+ | `ApproveQuestionByCode` (T3) | `private, no-store` |
| POST | `amastage/reject_question` | moderator+ | `RejectQuestionByCode` (T4) | `private, no-store` |
| POST | `amastage/hide_question` | moderator+ | `HideQuestionByCode` (T4b) | `private, no-store` |
| POST | `amastage/present_question` | host+ | `PresentQuestionByCode` (T5) | `private, no-store` |
| POST | `amastage/finish_question` | host+ | `FinishQuestionByCode` (T5) | `private, no-store` |
| POST | `amastage/set_submissions` | host+ | `SetSubmissionsByCode` (T5) | `private, no-store` |
| POST | `amastage/end_show` | host+ | `EndShowByCode` (T7) | `private, no-store` |

Where the sheet says it: S4 and "Who caches what" (list and pages 60 s at Cloudflare, browsers
`no-store`; "not yet" not kept; `live` kept by Cloudflare for its state's period, `max-age=0` for
browsers; the "not modified" tag computed without `asOf`, `asOf` in a header); "By show state"
(unknown code: 404 kept 60 s). Cloudflare's own cache follows `CDN-Cache-Control` and leaves
`Cache-Control` to the browser. **CORS on the public reads** (`live`, `list`, `page`, their
404s, and the 404 of an unknown or unclean path; a signed-in route's own 404 keeps the signed-in
answer below): they carry no credentials, so they always answer
`Access-Control-Allow-Origin: *` and never echo the request's `Origin` (an echo without
`Vary: Origin` would let a shared cache keep one origin's header for everyone) and never send
`Access-Control-Allow-Credentials`: the same headers and bytes with no Origin, an allowed one or a
foreign one. The signed-in routes keep the platform's origin check and echo, with `Vary: Origin`;
they are `private, no-store`. A path that is not clean (`//`, `/./`, `/../`) answers the JSON 404,
never the mux's redirect. The Worker (`sneat-sites:infra/sneat-api-proxy/worker.js`) does not
cache these routes yet (a later Worker change, not this slice). Every error other than the
not-found of an unknown code is `no-store`.

**Bodies** (strict JSON: sent as `application/json`, one object (not `null`, an array or a
value), every key spelled exactly as one of the route's fields, byte for byte (Go's decoder would
also take `Code` or `\u017fubmissions` for a field, by Unicode folding, and let the later one win),
no key twice, nothing after it, at most 6 KiB; any other form 400 `bad_request`):
- question commands: `{code, questionID, requestID?}` → `{status}`;
- `set_submissions`: `{code, rev, submissions, requestID?}` → `{submissions}`; `rev` is required
  (missing or negative: 400), the controls revision the staff board showed;
- `end_show`: `{code, requestID?}` → `{state}` (`ending` until the count, then `ended`);
- `submit_question`: `{code, requestID, text, displayName}` → `{id}`;
- `vote`: `{code, questionID, requestID?}` → `{voted: true}`;
- `withdraw_question`: `{code, questionID, requestID?}` → `{status}`.

The cap: a 300-character question sent entirely as `\uXXXX` surrogate pairs is 3,600 bytes, a
40-character name 480, the rest under 300; 6 KiB leaves room and refuses anything larger before it
is read in full (413). The facade's by-code wrappers check the code's form, the question ID's form
(`q_` + 18 base62), the request ID (1 to 128 bytes) and the question text and name **before any
read**.

**The author-only exception (`my_questions`).** Waiting and rejected questions are not public, and
outside the staff board only `my_questions` answers them: the verified caller's own, read from
their own person record and nothing else, so an author sees their own waiting text and the status
of each of their questions (owner-approved). It is per person and never kept by any cache
(`private, no-store`); no other person's question can reach it.

**Delayed repeats after another staff decision** (review of 2026-11-15, Major 3). A command that
arrives late, after its answer was lost and another member of staff decided, must not undo that
decision:

| Command | Why a late repeat cannot undo a later decision | Test (`TestDelayedReplays`) |
|---|---|---|
| `set_submissions` | open and paused alternate, so the state alone cannot tell a repeat (A opens, B pauses, A's repeat sees "paused" again: ABA). The body carries `rev`, the controls revision the staff board showed; the change applies only while the stored revision is still `rev`, else 409 `stale`; asking for the current state answers it whatever `rev` (an exact repeat). The revision moves with every change of the controls: submissions, present, finish, hide on air. | A/B/A refused `stale`; exact repeat ok; present, finish, hide on air each make an older `rev` stale |
| approve, reject | only from waiting; afterwards the current status, no write | approve after hide answers `hidden`; reject after approve answers `approved`; `v` unchanged |
| hide | one-way (hidden never returns) | hide after hide: no change |
| present | a finished question never goes on air again (409 `invalid_state`) | present after finish: refused, `v` unchanged |
| finish | a finished question stays finished; the question now on air is untouched | finish after present-over answers `finished`, the next question stays on air |
| end_show | one-way | End after End: no change |

**Coordinator's ruling (2026-11-15): `controls.rev` appears only in `HostBoardAnswer`** (the staff
board, staff-only, `private, no-store`), as `rev`; the sheet's "Not public" stands for every public
answer and every other answer, and a scan test checks that no other answer carries it.

**`requestID` on the staff commands, the vote and the withdrawal** is accepted (the host contract
sends it) and checked for length, but the steps' idempotency comes from their state: a staff
command on a question no longer in the step's status answers its status without writing (T3, T4),
the vote is one per person and question (T2), End on an ended show returns it. Only T1 derives its
record from the request ID. A withdrawal's limiter token names the call (slice 1, deviation 6), so
the same withdrawal within one second answers 429; after it, the same body.

## 3. New facade code (no storage change)

- **Space roles port.** `Options.SpaceRoles` answers the caller's roles in a Space (the user
  record's copy, Appendix B). Each role check asks it for the show's Space, as it asks the
  participant roles. The seven staff commands (approve, reject, hide, present, finish,
  set_submissions, End) check before their transaction and again at the start of every retry, so
  an owner demoted or a moderator who stops being a contributor between two attempts is refused on
  the retry (the port may keep a bounded cache, the sheet's 30 s). Two steps check once, before
  their transaction, and not on its retries: `CreateShow` (T0, slice 2, no HTTP route here) and
  the staff board read `HostBoardByCode`. That is acceptable under the sheet ("A command checked before the
  removal can still finish after it", Appendix B, "What the 30 s means"): a contention retry of
  either is the same call, already checked; T0 writes one new show, and the board read writes
  nothing, is never cached, and is checked again on the next poll, five seconds later. With the port, a caller's own Space roles are not
  used; with no port the caller has none (fail closed: no organiser, no moderator). The
  withdrawal reads no role at all: a failing roles port never blocks an author.
- **The one-a-second limit names the action** (review Major 4): every limiter token is the
  operation, the show (Space and happening) and the action's parts (the question; for set_submissions the
  revision sent and the target state, so two members of staff alternating pause and open from
  fresh revisions are each limited to one change a second), so a second action in another show, or another operation on the same question,
  within the second is refused, and only the same call's retry passes (per attempt admission, as
  before).
- **By-code wrappers**: `ApproveQuestionByCode`, `RejectQuestionByCode`, `HideQuestionByCode`,
  `PresentQuestionByCode`, `FinishQuestionByCode`, `SetSubmissionsByCode`, `EndShowByCode`,
  `RemoveOwnQuestionByCode`: sign-in, then the request's form, then the code (`ResolveCode`, the 60 s
  memory), then the existing step unchanged (its role check before and on
  every attempt, its limit, its retry answer).
- **`HostBoardByCode`** (the host contract's board): sign-in, code, Space roles, the staff level
  (host or organiser answer `host`, a moderator `moderator`, anyone else `ErrForbidden`); one
  read-only transaction reads S, the stamp, O, the controls (for `rev`) and the waiting queue (`status` = pending, ordered by
  `submittedAt`, 51 read to tell "more than 50"); the header's title and start through the
  Happenings port, outside the transaction, as T6. It answers `{v, removedAt, header, role, state,
  submissions, current?, mode, stampID, rev, queue[{id, text, name, submittedAt}], queueMore?, asOf}`:
  labels from O, state and submissions from the stamp (the public form, so `ending` after End),
  current from O. No account ID. Allowed after End (hide still works then). Cost per poll:
  4 + min(51, waiting) reads plus the role reads; at the host page's 5 s that is about 650 reads a
  minute per open staff page at a full queue ($0.0004 a minute).

The query uses the sheet's approved index (Appendix A, Indexes: questions `status` +
`submittedAt`). The index is not deployed anywhere yet (no index file names it); without it
Firestore refuses the query and the board answers 503. Deploying it is a wiring item, not this slice.

## 4. Errors: one table

Body: `{"error":{"code":"…","message":"…"}}`, the message fixed per code (never the facade's text,
never an ID). Checked in this order (`errors.Is`):

| Facade error | Status | Code | Retry-After |
|---|---|---|---|
| `ErrUnauthenticated`, `facade.ErrUnauthorized` (sign-in) | 401 | `unauthenticated` | |
| `ErrForbidden` | 403 | `forbidden` | |
| `ErrShowNotFound`, `ErrHappeningNotFound` | 404 | `show_not_found` | |
| `ErrQuestionNotFound` | 404 | `question_not_found` | |
| `ErrBadRequest` | 400 | `bad_request` | |
| `ErrTooFast` | 429 | `too_fast` | 1 |
| `ErrTryAgain`, `ErrNoFreeCode`, context cancelled or deadline | 503 | `try_again` | 2 |
| `ErrShowEnded` | 409 | `show_ended` | |
| `ErrShowNotStarted` | 409 | `show_not_started` | |
| `ErrSubmissionsClosed` | 409 | `submissions_closed` | |
| `ErrTooManyWaiting` | 409 | `too_many_waiting` | |
| `ErrListFull` | 409 | `list_full` | |
| `ErrNotVotable` | 409 | `not_votable` | |
| `ErrCountNotDue` | 409 | `count_not_due` | |
| `ErrStale` (set_submissions from an older `rev`) | 409 | `stale` ("The show changed; check and try again.") | |
| `ErrInvalidState` (the deprecated `ErrOnlyApprovedHidden` and `ErrAnotherOnAir` are never returned, so not listed) | 409 | `invalid_state` | |
| anything else (a storage failure, a port failure) | 503 | `unavailable` | |

The HTTP layer's own: malformed JSON, an unknown field, trailing data, an empty body, a missing
query parameter: 400 `bad_request`; a body over the cap: 413 `body_too_large`; a known path with
the wrong method: 405 `method_not_allowed` with `Allow`; an unknown path or a non-numeric `V`/`k`:
404 `not_found`; the database not reachable at the first request, or no sign-in verifier: 503
`unavailable`.

401 before 403 before 404: sign-in is checked before the code is looked up, so an anonymous caller
learns nothing about a code; a signed-in non-member gets 403 for a show whose code is public anyway
(the `live` route answers it). Unknown, malformed and retired codes answer the same bytes.

## 5. Tests (written first)

- Handler tests through `httptest` against the real facade on `sneatcoretesting.NewMemoryDB()`,
  with fake ports (participant roles, Space roles, the happening) and the platform verifier set to
  a fake that maps bearer tokens to user IDs.
- The auth matrix: anonymous, signed-in non-member, Space member (contributor, no show role),
  moderator (contributor + show moderator), host (show host), owner (Space owner) × every route,
  each on a fresh database populated with another author's waiting, rejected, hidden and approved
  questions; every cell's body and headers are scanned: no rejected or hidden text, no rejected
  question ID, no internal ID in any cell; waiting text and IDs and `rev` only on the staff board,
  to staff.
- Delayed repeats after another staff decision (the table in section 2); Space roles re-read on a
  retry (owner demoted, moderator no longer a contributor); limiter tokens per show and operation;
  a withdrawal with a failing roles port.
- CORS: the public reads, their 404s and the 404 of an unknown or unclean path the same headers and bytes for no Origin, a known one
  and a foreign one (the host's echo replaced); signed-in routes echo a known origin with
  `Vary: Origin` and refuse a foreign one; paths with `//`, `/./`, `/../` the JSON 404.
- Strict bodies: content type, a key twice (also in another case), `null`, arrays and values,
  nested values, cut and unreadable bodies.
- Replay: every command twice, byte-identical bodies (the withdrawal after a second).
- Oversized body (413), unknown field, trailing data, malformed JSON, empty body (400), wrong
  method (405), unknown path (404), bad `V`/`k` (404).
- No internal IDs: a scenario calls every route (successes and errors), and every body and header
  is scanned for the Space ID, the happening ID, every account ID and the claim's target.
- The contract: one golden file per route's answer (status, cache headers, body) under
  `api4amastage/testdata/contract/`; `go test ./api4amastage -update` rewrites them, so a change of
  shape shows in review and the TS client is aligned in the same PR.
- Facade: the by-code wrappers' refusal order, the board read (order, the 50 cap, "more", roles,
  the header port, after End, a storage fault).
- Statement coverage 100% (CI, `-race`); mutants ≥ 20 on the new code, killed and survived listed.

## 6. Owner and coordinator items

- The brief named the public routes `amastage/live/{code}`, `list/{code}`, `page/{code}/{n}`; the
  sheet (Appendix P, Routes) and the TS client use `amastage/board/{code}/live`,
  `…/list/{V}`, `…/page/{k}/{V}`. Built as the sheet and the client say.
- The brief asked for not-found on cancelled codes; the sheet's "By show state" answers a cancelled
  show's `live` with its state, kept 5 minutes, and the pre-show page (PR #12) shows "cancelled".
  Built as the sheet says; retired codes (tombstoned claims) answer not-found.

## Not built (named so they are not lost)

**The cancel step (T16) must close submissions and retire the code.** It is not built in this
slice, and the staff and submit steps rely on it: once a show is cancelled they must find
submissions closed (no submit, no change of submissions) and its code retired, so the by-code
routes answer the same not-found as for any unknown code after the 60 s memory.

**Host wiring needed for CORS on the public reads.** The handler sets `Access-Control-Allow-Origin:
*` itself and wins over the echo the host's `WrapWith` sets before it (sneat-go-host v0.7.1,
`httphost/wrap.go`: `allowedOrigin` then `Set("Access-Control-Allow-Origin", origin)`). But
`WrapWith` answers a foreign `Origin` with its own plain-text 403 before the handler runs, so
"identical for a foreign Origin" holds only once the wiring does one of: register
`/v0/amastage/board/*` without `WrapWith`'s origin check, or have the Worker drop `Origin` on the
origin fetch of `/v0/amastage/board/*` (they carry no credentials). The host's httprouter
redirects only when no route matches; the catch-all always matches, so path cleaning is the
handler's (done).

T6's build periods per instance and its 60 s fallback; the per-visitor lookup limits (60 a minute,
20 unknown codes an hour: they need the visitor's address, which needs an origin-proven header like
CommittedMe's); the Worker's caching and "not modified" of these routes; the queue index's
deployment; the sneat-go wiring (the extension in the list, the ports, the shutdown call).
