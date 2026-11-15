# Backend slice 4: plan (the HTTP layer)

Date: 2026-11-15. Source of truth: `sneat-co/backstage` main, `docs/askstage/STORAGE_SHEETS.md`
**revision 14** (Appendix P for routes and caching, Appendix T for the steps, Appendix A for limits),
the owner's answers of 2026-11-15 built in slice 3, and the frontend contracts written against the
sheet: `libs/extensions/askstage/runtime/src/lib/audience/audience-source.ts`,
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
  `r.PathValue` works. AskStage does the same: `GET` and `POST` on `/v0/askstage/*path`.
- Sign-in: `apicore.VerifyRequest` (origin, then the host's `apicore.GetAuthTokenFromHttpRequest`)
  puts the verified token in the context; the user ID is `sneatauth.AuthTokenFromContext(ctx).UID`.
  Nothing in a body names the caller.
- A long-lived facade per instance (the one-a-second limiter, the 60 s code memory, the vote copy
  and the count flights are instance memory): built once, on the first request, from
  `facade.GetSneatDB` (as `sneat-go/pkg/modules/bookius/bookiusext` builds its handler lazily).

Package `api4askstage` holds the routes, decoding, the error table and the cache headers.
`askstageext.Extension(options...)` registers them and takes the host's ports as options;
`askstageext.Shutdown(ctx)` calls the facade's `Shutdown`.

## 2. Routes

All under `/v0/`. "Code" is the 6-character show code (Sheet D).

| Method | Path | Sign-in | Facade | Cache headers |
|---|---|---|---|---|
| GET | `askstage/board/{code}/live` | none | `LiveByCode` | `Cache-Control: public, max-age=0`; `CDN-Cache-Control: public, max-age=N`, N = 5 (live, ending), 60 (scheduled, from 1 h before the start), 300 (scheduled earlier, ended, cancelled); `ETag` of the answer without `asOf`; `X-Askstage-As-Of` |
| GET | `askstage/board/{code}/list/{V}` | none | `ListByCode` | `Cache-Control: no-store`; `CDN-Cache-Control: public, max-age=60`; "not yet": `no-store` only |
| GET | `askstage/board/{code}/page/{k}/{V}` | none | `PageByCode` | as list; k not a closed page: 404 with both labels, kept 60 s |
| POST | `askstage/submit_question` | yes | `SubmitQuestionByCode` | `private, no-store` |
| POST | `askstage/vote` | yes | `VoteByCode` | `private, no-store` |
| POST | `askstage/withdraw_question` | yes | `RemoveOwnQuestionByCode` (new wrapper) | `private, no-store` |
| GET | `askstage/my_questions?code=` | yes | `MyQuestionsByCode` | `private, no-store` |
| GET | `askstage/host/{code}/board` | moderator+ | `HostBoardByCode` (new read) | `private, no-store` |
| POST | `askstage/approve_question` | moderator+ | `ApproveQuestionByCode` (T3) | `private, no-store` |
| POST | `askstage/reject_question` | moderator+ | `RejectQuestionByCode` (T4) | `private, no-store` |
| POST | `askstage/hide_question` | moderator+ | `HideQuestionByCode` (T4b) | `private, no-store` |
| POST | `askstage/present_question` | host+ | `PresentQuestionByCode` (T5) | `private, no-store` |
| POST | `askstage/finish_question` | host+ | `FinishQuestionByCode` (T5) | `private, no-store` |
| POST | `askstage/set_submissions` | host+ | `SetSubmissionsByCode` (T5) | `private, no-store` |
| POST | `askstage/end_show` | host+ | `EndShowByCode` (T7) | `private, no-store` |

Where the sheet says it: S4 and "Who caches what" (list and pages 60 s at Cloudflare, browsers
`no-store`; "not yet" not kept; `live` kept by Cloudflare for its state's period, `max-age=0` for
browsers; the "not modified" tag computed without `asOf`, `asOf` in a header); "By show state"
(unknown code: 404 kept 60 s). Cloudflare's own cache follows `CDN-Cache-Control` and leaves
`Cache-Control` to the browser; the Worker (`sneat-sites:infra/sneat-api-proxy/worker.js`) does not
cache these routes yet (a later Worker change, not this slice). Every error other than the
not-found of an unknown code is `no-store`.

**Bodies** (strict JSON, unknown fields refused, one value, at most 6 KiB):
- question commands: `{code, questionID, requestID?}` → `{status}`;
- `set_submissions`: `{code, submissions, requestID?}` → `{submissions}`;
- `end_show`: `{code, requestID?}` → `{state}` (`ending` until the count, then `ended`);
- `submit_question`: `{code, requestID, text, displayName}` → `{id}`;
- `vote`: `{code, questionID, requestID?}` → `{voted: true}`;
- `withdraw_question`: `{code, questionID, requestID?}` → `{status}`.

The cap: a 300-character question sent entirely as `\uXXXX` surrogate pairs is 3,600 bytes, a
40-character name 480, the rest under 300; 6 KiB leaves room and refuses anything larger before it
is read in full (413). The facade's by-code wrappers check the code's form, the question ID's form
(`q_` + 18 base62), the request ID (1 to 128 bytes) and the question text and name **before any
read**.

**`requestID` on the staff commands, the vote and the withdrawal** is accepted (the host contract
sends it) and checked for length, but the steps' idempotency comes from their state: a staff
command on a question no longer in the step's status answers its status without writing (T3, T4),
the vote is one per person and question (T2), End on an ended show returns it. Only T1 derives its
record from the request ID. A withdrawal's limiter token names the call (slice 1, deviation 6), so
the same withdrawal within one second answers 429; after it, the same body.

## 3. New facade code (no storage change)

- **Space roles port.** `Options.SpaceRoles` answers the caller's roles in a Space (the user
  record's copy, Appendix B). The by-code staff wrappers ask it for the resolved show's Space; with
  no port the caller has no Space roles (fail closed: no organiser, no moderator).
- **By-code wrappers**: `ApproveQuestionByCode`, `RejectQuestionByCode`, `HideQuestionByCode`,
  `PresentQuestionByCode`, `FinishQuestionByCode`, `SetSubmissionsByCode`, `EndShowByCode`,
  `RemoveOwnQuestionByCode`: sign-in, then the request's form, then the code (`ResolveCode`, the 60 s
  memory), then the Space roles, then the existing step unchanged (its role check before and on
  every attempt, its limit, its retry answer).
- **`HostBoardByCode`** (the host contract's board): sign-in, code, Space roles, the staff level
  (host or organiser answer `host`, a moderator `moderator`, anyone else `ErrForbidden`); one
  read-only transaction reads S, the stamp, O and the waiting queue (`status` = pending, ordered by
  `submittedAt`, 51 read to tell "more than 50"); the header's title and start through the
  Happenings port, outside the transaction, as T6. It answers `{v, removedAt, header, role, state,
  submissions, current?, mode, stampID, queue[{id, text, name, submittedAt}], queueMore?, asOf}`:
  labels from O, state and submissions from the stamp (the public form, so `ending` after End),
  current from O. No account ID. Allowed after End (hide still works then). Cost per poll:
  3 + min(51, waiting) reads plus the role reads; at the host page's 5 s that is about 650 reads a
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
  each on a fresh database.
- Replay: every command twice, byte-identical bodies (the withdrawal after a second).
- Oversized body (413), unknown field, trailing data, malformed JSON, empty body (400), wrong
  method (405), unknown path (404), bad `V`/`k` (404).
- No internal IDs: a scenario calls every route (successes and errors), and every body and header
  is scanned for the Space ID, the happening ID, every account ID and the claim's target.
- The contract: one golden file per route's answer (status, cache headers, body) under
  `api4askstage/testdata/contract/`; `go test ./api4askstage -update` rewrites them, so a change of
  shape shows in review and the TS client is aligned in the same PR.
- Facade: the by-code wrappers' refusal order, the board read (order, the 50 cap, "more", roles,
  the header port, after End, a storage fault).
- Statement coverage 100% (CI, `-race`); mutants ≥ 20 on the new code, killed and survived listed.

## 6. Owner and coordinator items

- The brief named the public routes `askstage/live/{code}`, `list/{code}`, `page/{code}/{n}`; the
  sheet (Appendix P, Routes) and the TS client use `askstage/board/{code}/live`,
  `…/list/{V}`, `…/page/{k}/{V}`. Built as the sheet and the client say.
- The brief asked for not-found on cancelled codes; the sheet's "By show state" answers a cancelled
  show's `live` with its state, kept 5 minutes, and the pre-show page (PR #12) shows "cancelled".
  Built as the sheet says; retired codes (tombstoned claims) answer not-found.

## Not built (named so they are not lost)

T6's build periods per instance and its 60 s fallback; the per-visitor lookup limits (60 a minute,
20 unknown codes an hour: they need the visitor's address, which needs an origin-proven header like
CommittedMe's); the Worker's caching and "not modified" of these routes; the queue index's
deployment; the sneat-go wiring (the extension in the list, the ports, the shutdown call).
