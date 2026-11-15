# Backend slice 8: plan (an organiser cancels a free show before live)

Source: the owner's answer of 2026-11-15 to revision 14's still-to-ask item 8, asked as "May an
organiser cancel a free show before it goes live? … A (recommended): yes. The show page reads
'Cancelled', and its calendar entry is cancelled with it. There is no money involved, so no refund
question." Answer: "Yes". The steps follow backstage `docs/askstage/SHOW_DATING_SHEET.md` (Sheet
1b, "Cancel before the start" row and D5), `SHOW_RECORD_SHEET.md` (1a F3, F4, F7) and
`STORAGE_SHEETS.md` revision 14 (T7's note, T16's cancel, Appendix B's cancel on a deleted entry,
Appendix P's "By show state").

Not in this slice: a host's (non-admin) cancel, a paid cancel and its refund, `start_show`, the
no-start sweep, notifications to subscribers.

## 1. Route, under `/v0/askstage/`, `Cache-Control: private, no-store`

| Route | Body | Answer |
|---|---|---|
| `POST cancel_show` (new) | `{spaceID, showID}` | 200 `{show}`: `state` `cancelled`, `publishedAt`, no `start` or `durationMinutes` (slice 7's rule for a cancelled entry); a show already cancelled: 200 with the show as it is, nothing written; 409 `invalid_state` (planning, live, ended, any other state; and, checked first, in any state including cancelled, a show that is not free: a charge, a refund, or a level other than `text`); 404 `show_not_found` (anyone but the Space's owner and admins, unsigned callers included; a show never made; not a show ID); 400 `bad_request`; 503 `unavailable` (calendar port not wired: nothing read or written) |
| `GET board/{code}/live` | unchanged | a cancelled show: `state` `cancelled`, the header's title, agenda and code, no counts, no start, no `current`, `pollSeconds` 0, Cloudflare 5 minutes |
| `GET board/{code}/host` | unchanged | a cancelled show: as `live`, no start (the calendar is not read) and no `current` |
| staff steps (`approve_question`, `reject_question`, `present_question`, `finish_question`, `set_submissions`, `end_show`) | unchanged | a cancelled show: 409 `invalid_state`, nothing written (the coordinator's ruling, 2026-11-15); `hide_question` (the owner's T4b, "at any time") and `withdraw_question` (the author's own) still answer |

Order of checks, as `publish_show`: sign-in (unsigned → 404) → body (400) → `spaceID` (400) →
owner/admin (404; the role is read from the request's Space before any show read) → show ID form
(404) → port wired (503) → the step. No new error code: the client's `api-errors.ts` already has
every code this route answers.

## 2. Reads and writes

| | Reads (sheet) | Reads (code) | Writes (sheet) | Writes (code) |
|---|---|---|---|---|
| Cancel | `S`, `C`, the claim, `O`; `SP`; `E` (6) | `S`, `C`, `O`; the port reads `SP`, `E` (5) | `S` (`cancelled`), `C` (submissions closed), the claim tombstone, `O.v` + 1, `B` (`cancelled`, submissions closed); `E` (status, canceled {at, by, reason `cancelled_before_live`}, version) (5–6) | `E` through `CancelShowEntry` (none when it is already cancelled or gone), then `B` (v, at, state, submissions, current cleared), `O` (v, current cleared), `C.submissions`, `S.state` (4–5); after the commit, this instance drops its vote copy of the show |
| repeat (cancelled) | — | `S` | — | none |
| refused | — | `S` | — | none |
| `live`, cancelled | `S` | `S`, `B` | — | none |
| a staff step, any show | as before | as before, plus `S` (1 more read) | as before | as before; none on a cancelled show |

## 3. Sheet says X, code does Y

1. **The claim tombstone (not written).** Sheet 1b's cancel row (and Appendix B, T13) retires the
   code; Appendix D says the server stops answering a retired code within 60 s. The owner's answer
   says "The show page reads 'Cancelled'". With a tombstone a visitor who opens the link after a
   minute gets "No show has this code", not "Cancelled". Code: the claim is kept, so the code keeps
   answering the cancelled show (Appendix P's row "cancelled … the state, no counts"), and the code
   is still never reused (the claim holds it). Writing less, nothing new stored. Open owner
   question.
2. **`sweepAt` (unchanged).** No sheet names it in a cancel's writes. Code: left as it is; the
   no-start sweep (not built) must skip shows that are not scheduled, as revision 14 says the sweep
   "always works the deadline out again … before acting".
3. **Cancel time, canceller and reason** are stored on the calendar entry only (D5); no sheet
   approves a cancel field on the show, so none is written.
4. **No separate entry read.** The brief's "read the entry via the in-transaction port read":
   `CancelShowEntry` reads `E` itself in the transaction (the port's contract), after AskStage's
   reads and before its writes; a separate `ShowEntryBrief` would be a 7th read with no use. An
   entry already cancelled is left as it is by the port (Calendarius `cancelSingleHappeningWith`);
   a missing one (`ErrShowEntryNotFound`) is no calendar write, and the cancel goes ahead (Sheet
   1b: "If `E` is already gone or cancelled: no calendar write, and the cancel goes ahead").
5. **A start already passed** (state still `scheduled`, nobody pressed Start): cancel is allowed. F3
   ties Cancel's end to Start being pressed, not to the clock.
6. **`live` for a cancelled show:** Appendix P, "the state, no counts … from `S` alone". Code: no
   tallies, no calendar read and no read of `O`; it reads `S` and `B` in one read-only
   transaction and takes `v` and `removedAt` from `B`, which every bump writes together with
   `O`'s (rule S5 still holds: the labels are the list's at one moment). `B` is still read for
   the public state, submissions and mode ("ending" vs "cancelled" is the note's form).
7. **Votes** are refused through T2's copy of `S` (state cancelled). The cancelling instance
   drops its copy when the cancel commits, so it refuses at once; another instance holding a
   fresh copy refuses up to 5 s late (accepted). **Submissions** are refused at once (`C`
   closed: `submissions_closed`).
8. **The list and pages** of a cancelled show answer as today (the approved questions stay
   readable): no sheet says whether the Cancelled page keeps them. Open owner question.
9. **Staff steps after a cancel** (the coordinator's ruling, 2026-11-15, "same treatment as an
   ended show"): approve, reject, present, finish and set_submissions are refused with 409
   `invalid_state`, nothing written. Nothing on `C` tells a cancel from a host's close and no
   new field is approved, so each of these steps reads `S` in its transaction, after `C` (an
   ended show is refused before it): 1 read more per step on a show that is not ended. A
   question already decided still answers as it is (nothing written), as before. **Hide is not
   refused**, though the ruling names it: the owner's T4b answer (2026-11-15) is "Yes, a
   moderator can hide anything at any time", and an ended show takes hide today; refusing it
   would leave no way to take an approved question off a Cancelled page while the list stays
   readable (item 8). To follow the ruling literally instead, add `refuseCancelled` after
   `getControls` in `HideQuestion` (one call). `withdraw_question` (the author's own) is not a
   staff step and still works (ruling N1).
10. **Frontend stub:** `host-source.ts`'s `cancel` sends `{code, requestID}` and expects `{state}`;
    the route takes `{spaceID, showID}` and answers `{show}`, as `publish_show` already does. Not
    changed in this slice (the dashboard's wiring is its own change).
11. **The question on air** (one can be presented before the show goes live): the cancel clears
    `current` on `O` and `B`, as End's count does (`end.go`); `C.current` and the question's
    `presenting` status are left as End leaves them (no staff step can run on a cancelled show).
12. **No CDN purge** (the coordinator's ruling F4, accepted): Cloudflare may serve a `live` built
    before the cancel, reading `scheduled`, for up to 5 minutes after it.

## 4. Tests

- Cancel: exact writes (show state only, controls submissions only, open `v` + 1, stamp v/at/state/
  submissions, entry cancelled with reason `cancelled_before_live` and by the organiser); the
  claim, `sweepAt`, `publishedAt` and every other field untouched; the answer has no date.
- Repeat: 200, the same show, no storage write, no calendar call. Entry already cancelled, entry
  gone: the show is still cancelled, no calendar write.
- Refusals write nothing: planning, live, ended, other states; a charge, a refund without a
  charge, a video level, each on a scheduled and on a cancelled show; unknown show; bad IDs; port
  unwired (no storage operation).
- A question presented before the cancel is not `current` afterwards (open, note, `live`, list,
  host board); the host board of a cancelled show has no start and does not ask the calendar.
- Staff steps on a cancelled show (facade, every stored record compared; HTTP, route by route):
  409 `invalid_state`; `withdraw_question` still answers.
- `everyFault` with the entry and the stamp in the snapshot.
- Privacy: `cancel_show` × every identity × {published show, plan, never made} → the unknown
  show's 404 byte for byte; a failing role port makes no storage operation.
- Races (real goroutines, held together after both read the show or the controls; a test fails
  when the hold timed out, so the two really met): cancel and a date change; cancel and a Publish
  repeat; cancel and the first Publish (the cancel saw a plan: refused, the show published
  whole); two cancels; cancel and a question submit; and the cancel-first order held exactly (a
  submit's read, the cancel's commit, then the submit: it runs again and is refused).
- Public after cancel: `live` reads cancelled (title, no counts, `pollSeconds` 0, 5 minutes),
  submit refused 409 `submissions_closed`, vote refused 409 `not_votable` at once on the cancelling
  instance.
- End to end: in memory over HTTP, and on the Firestore emulator over the facade (compared with
  the in-memory database).
- The address is `cancel_show` (literal), the body exactly `{spaceID, showID}` under the 6 KiB cap,
  and a calendar fault answers 503 with nothing cancelled.
- Goldens: `cancel_show`, `cancel_show_repeat`, `error_cancel_planning`, `live_cancelled`; existing
  goldens byte-identical.
- ≥ 25 hand-made mutants on new and changed lines.
