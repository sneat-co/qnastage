# Backend slice 9: plan (the organiser's list and page include published shows)

Why: the organiser's "My shows" screen calls `GET /v0/qnastage/planning_shows` and the planned page
calls `show_by_code`. Both answered plans only, so once a show was published the organiser could
not see it in the list, could not get back to it to cancel it, and the screen could not show "N of
20 not started". No storage change: no new index, field, collection or record. Same caller rule as
before (the Space's owner and admins; anyone else gets the unknown show's 404, byte for byte).

## 1. What changed

| Route | Before | After |
|---|---|---|
| `GET planning_shows?spaceID=` | the plans (state `planning`) | one list, newest first, of the shows in state `planning`, `scheduled` and `live`; each item carries `state` |
| `GET show_by_code?code=` | a plan; every other state: 404 | a show in state `planning`, `scheduled`, `live` or `cancelled`; `ended` and anything else: 404 `show_not_found`, as for an unknown code |

Shape: the existing `{show}` shape, unchanged and additive (`PlannedShow`). A scheduled or live show
carries `publishedAt`, `start` and `durationMinutes` exactly as `publish_show` answers it; a plan as
before (`start` and `durationMinutes` only when dated). A cancelled show carries `publishedAt` and
no date (slice 7's rule for a cancelled entry), and no questions (the shape never held any).

Where the start comes from: not from the show record. Publish stores `sweepAt` (start + 24 h) but not
the start or the length, so a published show's date is read from its calendar entry through the same
Happenings port a plan's date uses (`withDate`), one read per listed show. As in Publish's answer, a
published show whose entry is cancelled or has no start is answered without a date (a plan's date is
read as before).

Bounds: one equality query per state, each limited to 20 (`ShowsNotStarted`). Planning and scheduled
together can never exceed 20 (the create limit), so the bound there is the invariant. Nothing limits
live shows per Space (no step makes a show live yet, and the not-started limit does not count them),
so live uses the same 20.

## 2. Read cost

Storage reads are documents read; Firestore bills at least one read for a query that finds nothing.

| Case | Before | After |
|---|---|---|
| `planning_shows` | 1 query (at most 20 records) + 1 calendar read per plan | 3 queries (planning, scheduled, live; at most 20 records each, at most 20 for the first two together) + 1 calendar read per listed show (plan, scheduled or live) |
| `planning_shows`, a Space with only plans | 1 query + P calendar reads | 3 queries + P calendar reads; the two extra queries find nothing and are billed one read each (+2) |
| `show_by_code`, plan | claim + show + 1 calendar read + the role check | the same |
| `show_by_code`, scheduled or live | 404 (claim + show) | claim + show + role check + 1 calendar read |
| `show_by_code`, cancelled | 404 (claim + show) | claim + show + role check; no calendar read |
| `show_by_code`, ended or a state it does not know | claim + show + role check, 404 | claim + show, 404; the state is checked before the role lookup, so no lookup |
| `show_by_code`, unknown or retired code | claim only, 404 | the same |
| `show_by_code`, malformed code or signed out | no storage read | the same |
| `show_by_code`, signed-in caller who is not owner or admin | claim + show + role check | the same, for every state |
| `planning_shows`, refused caller | the role check only | the same (no storage read, no calendar read) |
| `list/{V}`, "not yet", right after a removal, on a show not yet changed or a cancelled show | 2 reads (open, show) | 1 (open) |
| `page/{k}/{V}`, "not yet" or out of range, same cases | 2 reads (open, show) | 1 (open) |
| `page/{k}/{V}`, an answer that uses the show | unchanged: 2 or 3 reads | unchanged |

## 3. Leftover from slice 8's review, and its two edges

`List` and `Page` (`read.go`) read the show (`readIfMayBeCancelled`) before the cheap checks. They now
check `v < asked version` ("not yet") and, in `Page`, `k < 0 || k >= page` ("not found") first, and
read the show only for an answer that uses it. For a show that exists the answers are byte-identical.

Two edges change, both only when the list's record (`open`) exists and the show record is missing (a
storage fault, never a state the steps make):

1. A future version (`V` above `open.v`): "not yet" (200, `no-store`, with the labels) instead of the
   error `show_not_found`.
2. A page out of range at a version already reached: "not found" with the labels (404, `notFound`,
   the page protocol's own answer) instead of the error `show_not_found`.

An answer that needs the show (a list at a reached version, an in-range page) still says
`show_not_found`. Both are pinned by `TestListAndPage_AMissingShowRecord`.

The two read-only transactions reset everything their workers fill (open, show, page, answer) at the
start of each attempt, so a retried transaction answers from its last attempt alone
(`TestListAndPage_ARetryAnswersFromItsLastAttemptAlone`).

## 4. Not included, and what the go-live slice must do

- Cancelled and ended shows in the list (history is a later slice); `show_by_code` for an ended show.
- Host-only access: only the Space's owner and admins, as before.
- Frontend: the planning screens (merged from main) already handle every state the new answers carry
  (types, badges, a Cancel on a scheduled row); the contract spec follows the new goldens. The planned
  page and its route match still take a plan only, so an organiser who opens a published show's address
  still lands on the audience page; widening them is the screens' own change.
- **Live shows are not bounded per Space.** The list reads each state with an equality query and a
  limit of 20, with no order (no new index), so a Space with more than 20 live shows would list the
  first 20 by document name, not the 20 newest. Nothing makes a show live yet (going live is not built),
  so at most a handful can exist. **Requirement for the go-live slice:** bound live shows per Space and
  count them with the not-started ones (planning + scheduled + live at most 20, or a stated separate
  limit), so the list is complete by the same invariant. `TestPlanningShows_QueriesAreBounded` proves
  the cut at 20 only, not which 20.
- A start-from-the-record cache: would need a new stored field.

## 5. Tests

- `planning_shows`: a mixed list (dated plan, undated plan, scheduled, live; cancelled and ended not
  listed), newest first, the scheduled item equal to Publish's own answer; a cancelled, missing or
  start-less entry leaves a published show undated; a failing calendar read leaves the date out;
  every query bounded (25 live shows listed as 20); a retried transaction lists each show once.
- `show_by_code`: scheduled, live, cancelled answered; ended unknown; non-member, member, host, anonymous
  and a failing role lookup get the unknown code's error for every state. Over HTTP the host and the
  moderator hold their roles on all five shows, and every identity but the owner and admins (signed out
  included) gets the unknown code's bytes on both routes; `planning_shows` answers them the planner's
  404 `show_not_found`, as on main (never 403, never an empty 200).
- Read counts with the counting helpers: 3 storage operations and one calendar read per listed show;
  `show_by_code` costs for plan, scheduled, live, cancelled, ended, unknown and malformed codes, signed-out
  and refused callers (storage reads, calendar reads, role lookups); a refused list reads nothing.
- The state is checked before the role lookup: ended and corrupt states (empty, unknown) are the unknown
  code for everyone and cost no lookup. A failing calendar read answers scheduled and live shows without a date.
- Missing show record on `List` and `Page` (future version, out-of-range page); a retried transaction.
- HTTP goldens: `planning_shows_mixed`, `show_by_code_scheduled`, `show_by_code_live`,
  `show_by_code_cancelled`, `error_show_by_code_ended`, `error_show_by_code_non_member`; every
  non-owner identity gets the unknown code's bytes for every state.
- Changed goldens: `planning_shows` and `planning_shows_dated` gain the seeded show (scheduled, now
  listed); the test calendar now answers the seeded show's length (60 minutes), as Calendarius always
  does, so the seeded show's `durationMinutes` is present in `planning_shows`, `planning_shows_dated`,
  `planning_shows_mixed` and `show_by_code_live`. Every other golden is byte-identical.
