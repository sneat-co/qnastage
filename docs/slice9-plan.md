# Backend slice 9: plan (the organiser's list and page include published shows)

Why: the organiser's "My shows" screen calls `GET /v0/askstage/planning_shows` and the planned page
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

| Case | Before | After |
|---|---|---|
| `planning_shows` | 1 query (at most 20 records) + 1 calendar read per plan | 3 queries (planning, scheduled, live; at most 20 records each, at most 20 for the first two together) + 1 calendar read per listed show (plan, scheduled or live) |
| `planning_shows`, a Space with only plans | 1 query + P calendar reads | 3 queries + P calendar reads (the two empty queries read no record) |
| `show_by_code`, plan | claim + show + 1 calendar read | the same |
| `show_by_code`, scheduled or live | 404 (claim + show) | claim + show + 1 calendar read |
| `show_by_code`, cancelled | 404 (claim + show) | claim + show; no calendar read |
| `show_by_code`, ended or unknown | claim + show, 404 | the same |
| refused caller (list or code) | the role check only | the same; nothing of the show's entry is read |

## 3. Leftover from slice 8's review

`List` and `Page` (`read.go`) read the show (`readIfMayBeCancelled`) before the cheap checks. They now
check `v < asked version` ("not yet") and, in `Page`, `k < 0 || k >= page` ("not found") first, and
read the show only for an answer that uses it. Answers are byte-identical; one read fewer for a
"not yet" or an out-of-range page right after a removal or on a cancelled show (`list` 2 to 1, `page`
2 or 3 to 1). The only difference is a storage fault: an open record whose show record is missing now
answers "not yet" for a future version instead of an error. `TestCancelShow_ReadCounts` pins the new
counts.

## 4. Not included

- Cancelled and ended shows in the list (history is a later slice); `show_by_code` for an ended show.
- Host-only access: only the Space's owner and admins, as before.
- Frontend: nothing in `libs/` or `apps/` calls these two routes yet, so no type changes (the client
  will read `state` to tell the shows apart).
- A start-from-the-record cache: would need a new stored field.

## 5. Tests

- `planning_shows`: a mixed list (dated plan, undated plan, scheduled, live; cancelled and ended not
  listed), newest first, the scheduled item equal to Publish's own answer; a cancelled, missing or
  start-less entry leaves a published show undated; a failing calendar read leaves the date out;
  every query bounded (25 live shows listed as 20); a retried transaction lists each show once.
- `show_by_code`: scheduled, live, cancelled answered; ended unknown; non-member, member, host, anonymous
  and a failing role lookup get the unknown code's error for every state.
- Read counts with the counting helpers: 3 storage operations and one calendar read per listed show;
  2 storage reads and 1 or 0 calendar reads for the page.
- HTTP goldens: `planning_shows_mixed`, `show_by_code_scheduled`, `show_by_code_live`,
  `show_by_code_cancelled`, `error_show_by_code_ended`, `error_show_by_code_non_member`; every
  non-owner identity gets the unknown code's bytes for every state.
- Changed goldens: `planning_shows` and `planning_shows_dated` gain the seeded show (scheduled, now
  listed); every other golden is byte-identical.
