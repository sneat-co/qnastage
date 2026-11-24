# Backend slice 11: plan (the sweep job)

Source: Sheet 1d (backstage `docs/qnastage/SHOW_GO_LIVE_SHEET.md`, revision 2, 2026-11-16), section
B, "C-5. What `sweepAt` holds" and "Storage (decided by the owner)". One background job with three
rules: a scheduled show nobody started is cancelled 24 hours after its planned start, a live show
nobody ended is ended 6 hours after going live, and an ended show nobody watched gets its count. No
new field, no new record and no new index: the job uses the approved `kind` + `sweepAt` index on
the collection group `shows` (Sheet 1a, R2).

Not in this slice: registering the job in `sneat-go` (wiring only, after the index is deployed) and
the scheduler's tick period.

## 1. `sweepAt` in every state (C-5)

| Write | `sweepAt` |
|---|---|
| Publish, a start change, Go live | unchanged (start + 24 h; now + 6 h) |
| `end_show` and the job's End | the end time + 60 s (when the count is due) |
| the count | `null` |
| `cancel_show` and the job's cancel | `null` |

Each value is set in the write to S the step already makes.

## 2. Shared write helpers

- `cancelScheduled` (`cancel.go`): Cancel's reads of C and O, the calendar call, the removal bump,
  C closed and S cancelled. `CancelShow` passes the organiser's `CancelShowEntry`
  (`cancelled_before_live`); the job passes `CancelShowEntryBySystem` (`no_start`).
- `endLive` (`end.go`): End's read of C (an ended show is left as it is), the state check, O, the
  bump, C closed with `endedAt`, S ended with `endedAt` and `sweepAt`. `EndShow` passes its
  one-a-second admission; the job passes none (no role check, no limit).

## 3. `(f *Facade) SweepShows(ctx, now) (SweepSummary, error)`

- **Finding due shows.** `DueShowsQuery`: collection group `shows`, `kind` = `qnastageShow`,
  `sweepAt` <= now, ordered by `sweepAt` then the document, pages of 100 continued with the
  driver's cursor, at most 5 pages per tick, or until `ctx` ends. `now` is used only here.
- **Key shape.** A result whose key is not `spaces/{spaceID}/ext/qnastage/shows/{showID}` is logged
  and counted as skipped.
- **Each show in its own transaction**, on the clock read inside the attempt. It acts only if the
  state is still the one the query found, `sweepAt` is set and not after that clock, and the show
  is free text (level `text`, no charge, no refund); a paid show is logged and skipped. By state:
  `scheduled` → cancel (without the calendar port the step fails); `live` → End; `ended` without
  usage → the count (`CountUsage`, after the transaction; not yet due is no action); any other
  state → `sweepAt` cleared.
- **Failures.** A show whose step fails is logged and counted in `failed`; the run goes on. The
  sweep answers an error only when the query fails.
- **No starvation** (the VM's ruling on qnastage#37): a skipped show (paid) gets its `sweepAt`
  moved one hour on in its guard transaction (its only write), and a failed show in a small
  transaction of its own (`retryLater`, under the same guard). So shows that never leave the due set
  by themselves cannot hold the first 500 places on every tick. A key of another shape is not
  QnAStage's record and is not written.
- **Summary:** `cancelled`, `ended`, `counted`, `cleared`, `skipped`, `failed`.

`qnastageext.SweepShows(ctx, now) (any, error)` has the shape of the host's cron sweep, for the host
to register (for example as `qnastage-shows`). It is not registered in `sneat-go` in this slice.

## 4. Index

Defined in `sneat-co/sneat-firebase` `firebase/firestore.indexes.json` (collection group `shows`,
`kind` ASC, `sweepAt` ASC), a separate PR. Merging it deploys it (that repo's deploy workflow runs on
push to main), so it lands only when the deployment is approved; the sweep is registered only after.

## 5. Tests

- Facade (`facade4qnastage/sweep_test.go`): the query never returns a null `sweepAt` on the
  in-memory adapter; the no-start cancel leaves exactly the records the host's Cancel leaves, with
  the entry cancelled by QnAStage (`no_start`); an entry already gone or cancelled; no calendar port;
  the forgotten End on the transaction's clock (a slow tick does not back-date it) and then the
  count; every guard; legacy states; a fault at every storage operation is one failed show and
  nothing half written; paging, the 5-page cap, bad keys and the deadline (the in-memory adapter
  cannot continue a field-ordered query, so paging is tested through a query seam there and on the
  driver in the emulator); more than 500 paid and failing due shows ahead of a free show, which is
  still swept by the second run; a retried attempt starts afresh (outcome and clock); two sweeps,
  and a sweep with the host's End, at once.
- Existing tests now prove `sweepAt`: End sets end + 60 s, the count and Cancel clear it.
- Emulator (`emulatortest`): `TestDueShowsQuery_NeverReturnsNullSweepAt` (a plan, a cancelled show and a
  counted show are never returned, on the emulator and in memory) and
  `TestSweepShows_PagesPastSkippedShows` (501 paid shows due at the same instant fill all 5 pages of
  the first run through Firestore's cursor; the second run reaches the free show and cancels it).
