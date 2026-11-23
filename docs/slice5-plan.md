# Backend slice 5: plan (a standalone show record, and planning)

Source: backstage `docs/amastage/SHOW_RECORD_SHEET.md` (Sheet 1a, revision 12): R1–R6 approved by
the owner 2026-11-15 (F12); the detail below them and readings M-1 to M-13 are the coordinator's
readings, followed here. Base: `STORAGE_SHEETS.md` revision 14. Sheet 1b (dating) is not built,
but its "the calendar entry has the show's ID" (F11) shapes the record: no `happeningID` field.

Not in this slice: dating and the calendar entry, Publish, payment, levels, subscribe, video, the
erasure job, the rules change in `sneat-firebase`.

## 1. What moves (R1, R2)

| Record | Before | After |
|---|---|---|
| show | `spaces/{space}/ext/calendarius/happenings/{showID}/ext/amastage` | `spaces/{space}/ext/amastage/shows/{showID}` |
| questions, people, voteCounts, board/* | under the show, as before | under the show, same shapes |
| AMAStage space record | approved, not written | `spaces/{space}/ext/amastage`, gains `showsCreated` (R3) |
| code claim | `ext/amastage/slugNamespaces/show/claims/{code}` | unchanged; target `{space}/{showID}` |

- `ShowRef { SpaceID, HappeningID }` becomes `ShowRef { SpaceID, ShowID }`. `NewHappeningKey` goes:
  AMAStage never reads the calendar entry itself. The two ports keep their interfaces and are given
  the show ID, which is the calendar entry's ID (F11): `ParticipantRoles(space, showID, user)`,
  `HappeningBrief(space, showID)`.
- The live answer's and the host board's title come from the show (M-4); the start still comes
  from `HappeningBrief(showID)`.
- No data migration: nothing is live.

## 2. What is new (R1, R3, R4, R5)

- `state` `planning` (new, the state at creation); `title` (≤ 100 bytes, 1 or more) and
  `description` (≤ 5,000 bytes) on the show.
- Show ID: `sh_` + the first 20 characters of base-32 (RFC 4648, lower case, no padding) of
  SHA-256 over `spaceID`, the caller's user ID and `requestID`, each as a 4-byte big-endian length
  and its UTF-8 bytes. `requestID` is 16 to 64 characters, else 400.
- **T0 create** (`CreateShow`): the Space ID, the caller's role and the request ID are checked
  first (they make the ID). Then one transaction reads S at the ID (exists → return it, write
  nothing, 200, whatever content the repeat carries, even content a new show would refuse); checks
  the new show's content (400); reads the space record, the Space's shows in `planning` and then in `scheduled`, at
  most 20 records together (two equality queries on the `state` index: the in-memory adapter the
  tests run on cannot answer `in` over a list), then up to 5 claim reads for a free random code. Refuses: count today ≥ 50 → 409 `perDay`; 20 found →
  409 `notStarted`; 5 clashes → 503 `try_again`. Writes: `showsCreated.day` + `showsCreated.count`
  (or creates the space record), creates S (`planning`, `code`), creates the claim. Nothing else.
- **`prepareForPublish`** (internal): the part of slices 1–4's T0 that Publish will take over
  (Sheet 1c): one transaction reads S (must be `planning`), creates the stamp, controls and open,
  and sets S `state` = `scheduled` and `stampID`. No route calls it. `CreateShowForTests` runs T0
  then `prepareForPublish`, so the tests of slices 1–4 reach a show past planning; it is exported
  only because the HTTP tests live in another package.
- **Edit** (`EditShow`): reads S; `planning` only; writes the changed `title` and/or `description`.
- **Delete** (`DeleteShow`): reads S and its claim; `planning` only, `charge` empty; deletes S and
  tombstones the claim (slugs `Release`) when the claim is live and targets this show. A missing
  show answers success.
- **List** (`PlanningShows`): `shows where state == planning limit 20`, sorted newest first in Go.
- **`ShowByCode`**: reads the claim and the show (one read-only transaction, no memory), then the
  owner/admin check in the show's Space; anything but a `planning` show → 404.
- **Who** (R5): `SpaceRoles` port answers `owner` or `admin`; unwired port, unsigned caller,
  non-member and member all get `ErrShowNotFound` (404). The caller's own `SpaceRoles` are not used.
- **Code resolution** (R5): `ResolveCode` reads the claim and then the show in one read-only
  transaction; a missing show or a `planning` one answers `ErrShowNotFound`, the unknown-code
  error, and is not remembered. Every by-code route goes through it, so one step covers all.

## 3. Routes (R5), under `/v0/amastage/`, every answer `Cache-Control: private, no-store`

| Route | Body / query | Answer |
|---|---|---|
| `POST create_show` | `{spaceID, requestID, title, description?, channel?: {platform, handle}, settings: {visibility?, callerSeconds, counters}}` | 201 `{show}`; repeat 200 `{show}`; 409 `limit_reached` + `"limit": "notStarted"` / `"perDay"`; 503 `try_again`; 400 `bad_request` |
| `POST edit_show` | `{spaceID, showID, title?, description?}` | 200 `{show}`; 400 out of bounds |
| `POST delete_show` | `{spaceID, showID}` | 200 `{}`, also when already gone |
| `GET planning_shows?spaceID=` | | 200 `{shows: [...]}` newest first |
| `GET show_by_code?code=` | | 200 `{show}` |

`{show}` = `{id, spaceID, state, code, title, description, createdBy, createdAt}`. Everyone but an
owner or admin of the Space, and every show not in `planning`: 404
`{"error":{"code":"show_not_found","message":"No show has this code."}}`, `private, no-store`,
byte-identical to the by-code routes' signed-in unknown-code answer.

Order of checks: sign-in (unsigned → 404, not 401) → body is one JSON object of the route's keys
(400) → `spaceID` form (400) → owner/admin (404) → field bounds (400) → the step.

Choices where the sheet is open (simplest taken):
- `limit` sits in the refusal's `error` object: `{"error":{"code":"limit_reached","message":…,"limit":"perDay"}}`.
- `channel` optional; `platform` and `handle` each 1–100 bytes. `settings.visibility` empty or
  `unlisted`; `counters` 10 or 200; `callerSeconds` > 0 (slice 1's checks).
- `title` required at create (1–100 bytes); `description` optional (≤ 5,000 bytes).
- Delete of a planning show with a charge: 409 `invalid_state` (cannot happen in this slice).
- Body cap for create and edit: 40 KiB (5,000 bytes of description sent as `\u00XX` escapes is
  30,000 bytes); the other routes keep 6 KiB.
- The one-a-second limit stays on create only (slice 1 had it), not on edit or delete.

## 4. Transactions: reads and writes (sheet's Appendix)

| Step | Reads (sheet) | Reads (code) | Writes (sheet) | Writes (code) |
|---|---|---|---|---|
| T0 create | ≤ 23 (27 with clashes) | 1 S + 1 space + ≤ 20 from 2 queries + 1–5 claims = ≤ 27 | 3 | 3 (space fields or insert, S insert, claim insert) |
| T0 repeat | 1 | 1 | 0 | 0 |
| edit | 1 | 1 | 1 | 0 or 1 |
| delete | 2 | 2 (1 if S is gone) | 1 delete + 1 write | 1 delete + 0 or 1 tombstone |
| list | ≤ 20 | ≤ 20 | 0 | 0 |
| show_by_code | 2 | 2 | 0 | 0 |
| ResolveCode, memory miss | claim (+ show) | 2 | 0 | 0 |
| prepareForPublish (tests only) | — | 1 | — | 4 (stamp, controls, open inserts/sets; S update) |

All reads come before any write; no path written is a prefix of another; `showsCreated.day` and
`showsCreated.count` are siblings and `showsCreated` itself is not written.

## 5. Storage definitions and indexes (R2, R6)

`.firestore-collections.yaml` is generated from `sneat-co/sneat-datatug`, never edited by hand.
This slice regenerates it (`fscheck.py snapshot --allow-unmerged`, the tool's mode for a draft
pull request) from a local, unpushed sneat-datatug commit that carries the definitions below; a
sneat-datatug pull request with those definitions must land first, and the snapshot is then
regenerated from its merge commit. The new paths need its
definitions: the old show subtree moves to `spaces/{space}/ext/amastage/shows/{show}/…`, the space
record `spaces/{space}/ext/amastage` gets an AMAStage row, and `targets.yaml`'s `snapshot_paths`
for amastage drops the Calendarius parents. The indexes live in those definitions' `indexes`
(this repo declares none):
- collection group `shows`: `kind + sweepAt`, `kind + state`, `kind + state + endedAt` (moved from `ext`);
- collection `shows`: `state` (new: T0's count and the list);
- collection group `shows`: `createdBy` (new, R6);
- collection `ext/amastage/slugNamespaces/show/claims`: `claimedBy` (new, R6).

## 6. Sheet says X, code does Y

1. Sheet: stored state `paid`; code: `scheduled` (slice 1). Not renamed; T0's count of 20 queries
   `state in (planning, scheduled)`, the code's name for the sheet's `paid`.
2. Sheet: "the resolved show is passed on to the route, so routes do not read it twice". Code:
   `ResolveCode` reads the show to refuse a plan, and each step reads it again inside its own
   transaction. Passing a show read outside a step's transaction into it would let the step act on
   a state that changed between the two reads (End, Cancel), and would split T6's one-moment read
   (S5). The second read costs at most one read per code per instance per 60 s (the memory).
3. Sheet: 404 message "No such show." Code: the built unknown-code message "No show has this
   code.", so a refusal is byte-identical to an unknown code on every route, as R5 requires.
4. Sheet: a planning refusal counts against the visitor's unknown-code limit (20 an hour, 60
   lookups a minute). Code: no per-visitor limit is built (slice 4: it needs the visitor's
   address); the refusal is the unknown-code error, so it will count the same once one is.
5. Sheet: the hourly check, the sweep and the usage count exclude plans. Code: none of them is
   built (the count of one show after End is, and a plan never reaches End).
6. Sheet: staff routes' 404 for unsigned callers. Code: as the sheet; the by-code signed-in routes
   keep their 401 for unsigned callers (slice 4), which says nothing about a code.
7. Sheet (R5): members' browser read rules in `sneat-firebase` change before any show is written at
   the new path. Code: not in this repository; nothing is deployed.
8. Sheet's example: `"stampID": null` in planning. Code: `""` (the field is a string since slice 1).
9. `api4amastage`'s rule "no answer carries a Space ID or an account ID" now has an exception: the
   five staff routes answer `spaceID` and `createdBy` (the sheet's answer), to owners and admins only.

## 7. Tests (in-memory database, as the repo does)

- Show ID: the hash's exact form (a fixed vector), length-prefixing (no run-together inputs).
- T0: planning record, claim shape and target, space record created then updated, nothing else
  written; repeat (same request ID, other content) returns the first show, counted once, no second
  code; 20 not started (planning and scheduled count, ended and cancelled do not); 50 a day exactly,
  including create-delete cycling; UTC day rollover; 5 clashes → `ErrNoFreeCode`, nothing written;
  after a delete a repeat creates again with a new code.
- Edit, delete, list, show_by_code: each state, bounds, missing show, repeat delete, code retired.
- Privacy: planning routes × {anonymous, signed-in non-member, member, admin, owner}, and the port
  unwired; a planning show × every by-code route × every identity → byte-identical to an unknown
  code (status, body, headers); a plan's code is never remembered. `show_by_code` with a failing
  Space roles port (an error, a deadline, a cancel) × a plan's code vs a code never claimed →
  byte-identical 404 (the failure is logged). The other staff routes read the caller's role from
  the request's Space before any show read, so their answer does not depend on the plan existing.
- Competing creates (real goroutines over the in-memory Firestore profile, held together after both
  have read the space record): for the 20th slot and for the 50th of the day → one success, one
  `limit_reached`, one counter step, one claim, and at least one retry.
- Goldens for every new route and error; existing goldens unchanged.
- Hand-made mutants ≥ 25 on new and changed lines, listed in the PR.
