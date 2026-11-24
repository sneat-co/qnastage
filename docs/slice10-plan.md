# Backend slice 10: plan (going live for a free text show)

Source: Sheet 1d (`SHEET-1D.reference.txt`, revision 2, 2026-11-16), the owner's G1 and G2 and
the coordinator's decisions C-1 to C-11. A text show goes live only when the host presses "Go
live" (G1); nothing happens automatically at the planned time. The window to press it is from 30
minutes before the planned start until 24 hours after it (C-5), and a live show nobody ends is
ended by the sweep job 6 hours after going live (G2). No storage change: no new index, field,
collection or record (`start_show` needs none).

Not in this slice: the client changes (the Go-live button and the limit text on the screens), the
sweep job, and clearing `sweepAt` in `end_show`/`cancel_show` — those are slice 11 and the client
slice.

## 1. Route, under `/v0/qnastage/`, `Cache-Control: private, no-store`

`POST start_show`, body `{spaceID, showID}`. Answer: 200 `{show}` with `state` `live`, `start` and
`durationMinutes` from the entry, exactly as `publish_show` answers it; a show already live
answers as it is now (2 reads, 0 writes), so a repeat or two admins at once both answer the show
with its date. Refusals, in order:

1. `spaceID` bad → 400 `bad_request`; not the Space's owner or an admin, or a malformed `showID` →
   404 `show_not_found`; a role-port failure → 503; only then, no calendar port → 503
   `unavailable`. This is `planShow`, byte for byte Publish's and Cancel's order, so the 404 for
   an outsider is identical with and without the calendar port.
2. One transaction, `now` read from the clock inside each attempt:

| Step | Case | Answer |
|---|---|---|
| 1 | read S; missing | 404 `show_not_found` |
| 2 | level is not `text`, or S has a charge or a refund | 409 `invalid_state` (checked before any state branch) |
| 3 | state `live` | read E, tolerating a missing entry or one without a start; answer the show as it is (2 reads, 0 writes) |
| 4 | state is not `scheduled` (`planning`, `ended`, `cancelled`, the job's included) | 409 `invalid_state` |
| 5 | read E: missing | 409 `no_calendar_entry` |
| 6 | entry cancelled | 409 `invalid_state` |
| 7 | entry has no start | 503 `unavailable` (a faulty adapter fails closed) |
| 8 | now earlier than start − 30 min | 409 `invalid_state` |
| 9 | now at or after start + 24 h | 409 `invalid_state` |
| 10 | read O; write | the stamp (`v` + 1, `at`, `state` `live`) and O's `v` (one `bump`, no removal); S: `state` `live`, `sweepAt` = now + 6 h |

A successful Go live: 3 reads, 3 writes, plus the role check. Controls C are not read or written
(C-6); the calendar entry is not written. Nothing is written on any refusal. No new error code.

The window's named constants sit next to `NoStartAfterHours` in `const4qnastage`:
`StartLiveWindowMinutes` (30) and `LiveSweepAfterHours` (6).

## 2. `create_show`'s limit counts live shows

`notStarted` now reads `planning`, `scheduled`, then `live` (C-3): going live changes no count, so
a Space with 19 plans and 1 live show cannot create a 21st plan. The refusal stays
`limit_reached` with `limit` `notStarted`; only the server message changes, to "This Space has 20
shows planned, published or live.", and the contract golden `error_limit_not_started.json` is
regenerated. `planning_shows` (slice 9) is unchanged: its three bounded queries now never exceed
20 together, so nothing is cut.

## 3. What is NOT built

- The client (the Go-live button on the My shows row and in place on the plan page during the
  publishing visit, the timer that enables it at start − 30 min, and the planning API's `start`
  step and refusal sentences).
- The background job (`SweepShows`): the no-start cancel, the forgotten-End, the finish-an-End
  count, and its `sweepAt` query on the approved index.
- Clearing `sweepAt` in `end_show` (the end time + 60 s) and `cancel_show` (`null`): those writes
  belong to the sweep slice, which needs them; `start_show` sets `sweepAt` but nothing reads it
  yet, and nothing is cleared here.
- No index, no `end_show`/`cancel_show` change, no paid video shows, no host-role authority.

## 4. Tests

- Facade (`facade4qnastage/start_test.go`): the exact writes (S `live` with `sweepAt` = now + 6 h,
  the stamp bumped to `live`, O's `v`; controls, claim and entry untouched, the calendar only
  read); a repeat answers live with the date and writes nothing (2 reads), tolerating a missing
  entry or one without a start; every refusal row of the table, with nothing written and no
  calendar call; a fault at every storage operation leaves everything unchanged; `now` re-read per
  attempt (a retry writes the retry's time); two Go lives at once both answer live with the date
  and bump once; non-owners get `ErrShowNotFound` with no storage read. `create_show`'s count test
  now proves live counts and ended/cancelled free one slot each.
- HTTP (`api4qnastage/start_test.go`): the route, body and every refusal class; the auth matrix
  with and without the calendar port; the non-admin 404 is byte-identical with and without the
  calendar port. Contract goldens: `start_show`, `start_show_repeat`, `error_start_planning`,
  `error_start_video`, `error_start_no_entry`, `error_start_entry_cancelled`,
  `error_start_too_early`, `error_start_too_late`, `error_start_not_found`,
  `error_start_unavailable`, and the regenerated `error_limit_not_started`.
