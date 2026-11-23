# Backend slice 6: plan (dating a show through the calendar port)

Source: backstage `docs/amastage/SHOW_DATING_SHEET.md` (Sheet 1b, revision 4): D1–D5 approved by the
owner 2026-11-15 (G12); readings N-1 to N-10 are the author's and the coordinator's, followed here.
Builds on Sheet 1a (slice 5, `docs/slice5-plan.md`) and `STORAGE_SHEETS.md` revision 14.

Not in this slice: Publish, payment, levels, subscribe, video, the sweep, the hourly check, T13, T16.

## 1. The port (D3; calendarius `backend/facade4calendarius/show_entries.go`, main `9542edab`)

AMAStage declares its own interface (`facade4amastage.ShowEntryPort`, as for `Happenings` and
`ParticipantRoles`) and does not import Calendarius. The host adapts it to
`facade4calendarius.ShowEntries`, converting `ShowRef` to `ShowEntryRef`, `ShowSchedule` to
`ShowEntrySchedule`, and the two errors below.

```go
type ShowEntryPort interface {
	CreateShowEntry(ctx, tx dal.ReadwriteTransaction, actorUserID string, show dal4amastage.ShowRef, title string, schedule ShowSchedule) error
	UpdateShowEntrySchedule(ctx, tx, actorUserID string, show dal4amastage.ShowRef, schedule ShowSchedule) error
	UpdateShowEntryTitle(ctx, tx, actorUserID string, show dal4amastage.ShowRef, title string) error
	DeleteShowEntry(ctx, tx, actorUserID string, show dal4amastage.ShowRef) error
	CancelShowEntry(ctx, tx, actorUserID string, show dal4amastage.ShowRef, reason string) error
	CancelShowEntryBySystem(ctx, tx, show dal4amastage.ShowRef, reason string) error
}
type ShowSchedule struct { Date, Time, TimeZone, UTCOffset string; DurationMinutes int }
```

- `ErrShowEntryExists` (adapter: `ErrShowEntryAlreadyExists`) and `ErrShowEntryNotFound` (adapter:
  `ErrShowEntryNotFound`). `ErrNotAShowEntry` and `ErrShowExtensionNotRegistered` are faults: they
  pass through and answer 503 `unavailable` (logged).
- D5's reasons are constants: `no_start`, `payment_returned`, `cancelled_before_live`.
- Calling convention: in each step's transaction AMAStage does its reads, then at most one port call
  (which reads and writes the entry), then its own writes.
- Unwired port: the dating routes answer `ErrCalendarUnavailable` (503 `unavailable`, the built
  refusal for a host that lacks a part). Create, edit, delete and the list work as in slice 5;
  edit and delete then make no calendar call (no plan can have a date without the port).

## 2. Routes, under `/v0/amastage/`, `Cache-Control: private, no-store`

| Route | Body | Answer |
|---|---|---|
| `POST set_show_date` | `{spaceID, showID, date, time, timeZone, utcOffset, durationMinutes}` | 200 `{show}` with `start`, `durationMinutes`; 409 `already_dated` "This show already has a date" |
| `POST change_show_date` | the same | 200 `{show}` with `start`, `durationMinutes`; 409 `no_calendar_entry` "This show's calendar entry is missing"; 409 `limit_reached` + `"limit": "moves"` |
| `POST remove_show_date` | `{spaceID, showID}` | 200 `{show}` (no `start`), also when the plan had no date |
| `POST edit_show`, `delete_show` | unchanged | unchanged |
| `GET planning_shows`, `show_by_code` | unchanged | each show gains `start` and `durationMinutes` when dated (omitted otherwise) |

Order of checks as slice 5: sign-in (unsigned → 404) → body (400) → `spaceID` (400) → owner/admin
(404) → show ID form (404) → port wired (503) → schedule (400) → the step. Everyone but owners and
admins gets the unknown show's 404 byte for byte; the role is read from the request's Space
before any show read, so a failed lookup (503) never depends on the show existing.

Schedule rules: date, time, time zone and offset all set, checked by the contract's own
`calendariusmodels.EventHappeningSpec.Validate` (the offset must match the zone at that wall time);
`durationMinutes` 1 to 10,080; the start must be in the future (N-4). Body cap 6 KiB.

State rules: set and remove only in `planning` (N-2); change in `planning` or `scheduled` (the
code's name for revision 14's `paid`); `live`, `ended`, `cancelled`: 409 `invalid_state` (N-4, date
frozen). After Publish a start change counts toward 2 (D4); a length change alone does not (N-3).

## 3. Steps: reads and writes (sheet's step table)

| Step | Reads (sheet) | Reads (code: AMAStage + port) | Writes (sheet) | Writes (code) |
|---|---|---|---|---|
| Set date | S; SP; E | S + port (SP, E) | create E | port: create E |
| Change, plan | S; SP; E; CM | S + port | E | port: E |
| Change, published, start moved | S; SP; E; CM | S + port | E; `moves.count`, `sweepAt` | port: E; S (2 fields) |
| Remove date | S; SP; E | S + port | delete E | port: delete E (none if absent) |
| Rename (edit) | S; SP; E; CM if E | S + port when the title changed | S.title; E.title if E | port: E.title if E; S |
| Delete a plan | S; the claim; SP; E | S, claim + port | delete E if E; delete S; tombstone | port; S delete; tombstone |
| Cancels | — | not built | — | — |

`moves.count` and `sweepAt` are siblings of no other written path; `moves` is never written whole.
The port's own reads (SP, CM) are Calendarius's; the fake reads E only.

## 4. Sheet says X, code does Y

1. Sheet: AMAStage reads the start where needed through the entry. Code: a published show's
   current start, for "did the start move", is `sweepAt − 24 h`: Publish sets `sweepAt` = start +
   24 h (D2's table, Sheet 1c), only AMAStage can move a show's entry (G9), and the change step's
   sheet reads (S; SP; E; CM) include no other read of the start. A published show with no
   `sweepAt` counts the change as a move. **The rule** (accepted by the coordinator 2026-11-15):
   after Publish, `sweepAt` always equals the entry's start + 24 h after every dating step, so
   `sweepAt − 24 h` is the current start; a test pins the invariant over a run of changes.
2. Sheet: the planned page and the list read the entry (+1 read per show). Code: through the
   existing `HappeningBrief` port, outside the transaction, as `Live` and the host board do. Its
   start is an instant, so the answer has `start` (UTC) and `durationMinutes`, not the time zone.
   A failed entry read is logged and leaves that plan's two fields out; the plans are still
   answered (the list had no calendar dependency before this slice).
3. Sheet: bodies not given. Code: the port's five schedule fields, by their Calendarius names.
4. Sheet: "Change … with a future start". Code: every set and change sends a start in the future
   (400 otherwise), also a length-only change.
5. Sheet: change on an undated plan is not covered. Code: 409 `no_calendar_entry` (the port's
   not-found). Remove on an undated plan: 200 (a repeat of a remove is a success).
6. Sheet: the move limit's answer is not named. Code: 409 `limit_reached` with `"limit": "moves"`,
   slice 5's limit shape.
7. Sheet: edit's and delete's calendar call. Code: edit calls the port only when the title
   changes; with the port unwired, edit and delete make no calendar call.
8. Cancels (D3, D5, G10): no cancel path exists in the code. Not built, so not wired: the organiser
   or host cancel before live (T16's cancel, revision 14 T7's note), the no-start sweep, T13's
   payment-returned cancel, T14's hourly check. Each will call `CancelShowEntry` (reason
   `cancelled_before_live`) or `CancelShowEntryBySystem` (`no_start`, `payment_returned`) in its
   own transaction when built.
9. Sheet: edit's reads are S; SP; E; CM. Code: `edit_show`'s answer carries no `start` (no extra
   read); `show_by_code` and the list do.
10. Sheet: the two 409 messages, verbatim, without a final full stop (the built messages have one).
11. Sheet: Publish reads the entry and sets `sweepAt`. Code: Publish is not built; tests reach a
   published show by `prepareForPublish` and set `sweepAt` and the entry directly.
12. Sheet: R1's title is 1 to 100 bytes. Code: a title must also pass the calendar contract's own
   title rule (`EventHappeningSpec.Validate`: valid UTF-8, no leading or trailing whitespace),
   since it becomes the entry's title on dating. A title the calendar would refuse is a 400 at
   create and edit (refused, not trimmed), never a 503 at dating. Both fakes run the same
   `Validate` on every entry they write.
13. `planning_shows` does not carry `notStarted`/`limit`: the count is planning plus scheduled
   shows, and the list queries planning only, so it would cost the scheduled query (at least one
   billed read).

## 5. Tests (in-memory database)

- The fake port writes its entry into the same in-memory database, inside the caller's
  transaction, at `spaces/{space}/ext/calendarius/happenings/{showID}` (test code only, which the
  `firestore-collections` check does not load). So the transaction covers it: a fault after the
  port call rolls the entry back, and the in-memory profile's Firestore ordering refuses a read
  after the port's write. It enforces the contract: same ID, refuses a second create, missing
  entry errors, a cancelled entry left as it is, D5's reasons, an actor for person operations; it
  records every call and can fail any one.
- `everyFault` over each step with the entry in the snapshot: a fault at any storage operation
  (AMAStage's or the port's) leaves the show, claim and entry unchanged. Plus a port error with no
  storage fault: nothing written.
- Each step: states, bounds, limits (2 moves; a length change is not one), repeats, unwired port.
- Privacy: the three new routes × every identity, a failing role port × existing and unknown show.
- Contract goldens for each new route and error; existing goldens unchanged.
- Slice 5 leftover: create A, create B, repeat A in the same second → 200 with A.
- ≥ 25 hand-made mutants on new and changed lines, listed in the PR.
