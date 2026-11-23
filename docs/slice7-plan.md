# Backend slice 7: plan (the show level, and publishing a free text show)

Source: backstage `docs/amastage/SHOW_PUBLISH_SHEET.md` (Sheet 1c, revision 4): P1–P3 approved by
the owner 2026-11-15 (H12); readings T-1 to T-9 and sections A and B are the author's and the
coordinator's, followed here. Builds on Sheet 1a (slice 5), Sheet 1b (slice 6) and
`STORAGE_SHEETS.md` revision 14.

Not in this slice: payment and checkout, video Publish, Start, the no-start sweep, subscribe, the
upgrade from text to video, and the organiser's cancel before live (section 5).

## 1. Routes, under `/v0/amastage/`, `Cache-Control: private, no-store`

| Route | Body | Answer |
|---|---|---|
| `POST create_show` | slice 5's, plus `level?: {kind}` and `settings.counters?` | as slice 5; `{show}` gains `level` |
| `POST edit_show` | slice 5's, plus `level?: {kind}` | as slice 5; `{show}` gains `level` |
| `POST publish_show` (new) | `{spaceID, showID}` | 200 `{show}` (`state` `scheduled`, `level`, `start`, `durationMinutes`, `publishedAt`); a show already published: 200 with the show as it is now, nothing written; 409 `video_not_available` "Paid video shows are not available yet"; 409 `no_calendar_entry` (no date); 409 `start_passed` (start not in the future); 409 `invalid_state` (entry cancelled, or a charge; or a state that is neither planning nor published); 503 `unavailable` (calendar port not wired, or an entry read without a start) |
| the other staff and dating routes | unchanged | `{show}` gains `level` |
| `GET board/{code}/live`, `GET host_board` | unchanged | `header` gains `description` (the agenda, T-7), left out when empty |

- `level.kind`: `text` or `video`, anything else 400. Left out at create: `text` (T-1; Sheet A:
  "Create writes `{ "kind": "text" }`"). Changed freely while planning (edit); fixed at Publish,
  since edit answers 404 for any show past planning (Sheet 1a, R5).
- `settings.counters`: left out → 10 ("small"); 10 or 200; anything else (0 included) 400 (P3).
  `callerSeconds` stays required and positive (P3: "required today").
- Order of checks for `publish_show`, as the dating routes: sign-in (unsigned → 404) → body (400) →
  `spaceID` (400) → owner/admin (404; the role is read from the request's Space before any show
  read) → show ID form (404) → port wired (503) → the step. A `video` plan and a `text` plan give
  everyone but owners and admins the same 404.
- Every answer that sends `Retry-After` (429 `too_fast`, 503 `try_again`, public or signed in) also
  sends `Access-Control-Expose-Headers: Retry-After`.

## 2. Publish: reads and writes (Sheet 1c, B)

| | Reads (sheet) | Reads (code) | Writes (sheet) | Writes (code) |
|---|---|---|---|---|
| Publish | `S`; `E` | `S`; `E` through the port, in the transaction | `S` (state, publishedAt, stampID, sweepAt); create `C`, `O`, `B` | insert `B`; set `C`, `O`; update `S` (4 fields) |
| repeat (already published) | — | `S`; `E` | — | none |
| video plan | — | `S` | — | none |
| stamp ID clash | "the transaction runs again with a new one" | the step runs again, at most 5 times, then 503 `try_again` | | |
| create, edit | as 1a | as slice 5–6; `level` is in the same insert or the same 1 update | | |

Initial values exactly as slices 1–6's initializer (moved from `prepareForPublish`): `C`
{submissions open, voting open, current null, rev 0, endedAt null, stampID}; `O` {v 0, removedAt
0, current null, stampID, nextNumber 1, page 0, pageChangedAt {}, statusOf {}, entries []}; `B`
{v 0, removedAt 0, at = now, state scheduled, submissions open, current null, mode listen (10) or
poll (200)}. `sweepAt` = the entry's start + 24 h (slice 6's invariant). The code claim and the
calendar entry are not written.

## 3. Sheet says X, code does Y

1. Sheet: Publish reads `E` in its transaction, "through the existing ports". Code: the existing
   ports cannot: `Happenings.HappeningBrief` reads outside the transaction, so a date change
   committed between that read and Publish's commit would leave `sweepAt` on the old start
   (breaking slice 6's invariant). AMAStage's own `ShowEntryPort` gains one read,
   `ShowEntryBrief(ctx, tx, show)`, in the caller's transaction (start, length, cancelled; missing
   → `ErrShowEntryNotFound`). Before wiring, the host's adapter implements it; Calendarius's
   `ShowEntries` (main `9542eda`) has no read operation today.
2. Sheet: the refusals for a plan without a date, a past start, a cancelled entry and a charge are
   not named. Code: 409 `no_calendar_entry` (slice 6's code), 409 `start_passed` (new), 409
   `invalid_state`, 409 `invalid_state`.
3. Sheet: a repeat Publish is not covered. Code: the level is checked first, in any state (video:
   409); then by state: `planning` publishes; `scheduled`, `live`, `ended` and `cancelled` answer 200
   with the show as it is now, nothing written (so two Publishes at once both answer 200), without a
   date when the entry is gone, cancelled or has no start; any other state is 409 `invalid_state`.
   An entry read that answers nothing is no entry; one without a start fails closed (503
   `unavailable`, never `start_passed`).
4. Sheet: `level` "which Sheet 1a leaves `null`". Code: create always writes `{kind}`; a stored
   `null` (none exists) reads as `text` (T-1). The record's price fields (revision 14) stay unset
   and are left out of the stored level.
5. Sheet: T-3's `text_only` refusal on Sheet C, video and streaming routes. Code: none of those
   routes exists (the built routes are the text question, vote, moderation, submissions, End and
   board routes), so nothing is added.
6. Sheet: "the instance memory": after Publish the code resolves at once on this instance, since
   the memory never keeps a plan (slice 5); Cloudflare's 60 s copy of the unknown answer remains
   (M-13).
7. Sheet: `video_not_available`'s message verbatim, without a final full stop (slice 6's rule).
8. The end-to-end run stops at End's 409 `show_not_started`: no step takes a show live (Start is
   not in this slice), and End refuses a show that has not gone live (revision 14, T7). Vote comes
   after approve (only an approved question takes votes).
9. Sheet: T-7, "the agenda reaches the public page in the cached `live` answer, which already reads
   the show" (H6). Code: `live` and the staff board carry `header.description` from the show record
   they already read (no extra read). This changes slices 1–4's goldens `live_scheduled`,
   `live_live`, `live_ending`, `host_board_host` and `host_board_moderator` (the seeded show now has
   an agenda).

## 4. Tests

- Publish: exact records (`S` fields, `C`, `O`, `B`, listen and poll), the claim and the entry
  untouched; repeat writes nothing and answers the same; each refusal writes nothing; stamp
  clashes; a failing random source; `everyFault` with the entry in the snapshot; `ResolveCode`
  flips at once; the move rule after Publish (`sweepAt` = start + 24 h).
- Level and counters: defaults, explicit values, refusals, edit while planning, 404 after Publish.
- Privacy: `publish_show` × every identity × {text plan, video plan, never made} → the unknown
  show's 404 byte for byte; a failing role port answers the same for an existing and a missing show.
- Races (real goroutines, held together after both read the entry or the show): two Publishes;
  Publish and delete; Publish and a date change.
- End to end, real routes only: in memory over HTTP, and on the Firestore emulator over the
  facade (compared with the in-memory database).
- Goldens for the new route and errors; existing goldens change only by `level` in `{show}` and
  `Access-Control-Expose-Headers` on `error_too_fast`.
- `CreateShowForTests` and `prepareForPublish` are removed: tests reach a published show through
  create, set date and publish.
- ≥ 30 hand-made mutants on new and changed lines, listed in the pull request.

## 5. Organiser cancel before live: not built

Missing from the approved sheets: revision 14's still-to-ask item 8 ("may an organiser cancel an
unpaid show before it starts, with no refund decision?") is not answered, and Sheet 1b repeats it
("Unpaid shows: … still revision 14's item 8"); no sheet names the route, its body, its answer or
its refusals; a host's cancel (1a F3, N-6) needs the calendar host role (calendarius PR 149, open).
