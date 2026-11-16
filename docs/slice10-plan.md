# Backend slice 10: plan (show languages, and the organiser's list filtered by language)

Why: the owner, 2026-11-16: "Show must have language settings and be filterable by language (slice
[]string field)". One new field on the show record; no new collection, document path, index or query.

## 1. The field

`spaces/{space}/ext/askstage/shows/{showID}` gets `languages`: a list of lower-case ISO 639-1 codes
(the base of a BCP 47 tag: "en", "de", "pt"), 1 to 5, no repeats, in the order given; the first is
the primary language. The planned and the published show are the same record, so the field reaches
both.

| Rule | Where |
|---|---|
| 1 to 5 codes (`MinShowLanguages`, `MaxShowLanguages`), each on the fixed allow-list (`ShowLanguageCodes`, the 183 current ISO 639-1 codes, lower case only), none repeated | `dbo4askstage/languages.go`: `ValidateShowLanguages`, called by `ShowDbo.Validate()`, `CreateShowRequest.Validate()` and `EditShowRequest.Validate()` |
| lower-case and drop repeats (first kept, order kept) before validating | `NormalizeShowLanguages`, called by CreateShow and EditShow |
| left out on create (an old client): `["en"]` (`DefaultShowLanguage`) | `CreateShowRequest.normalized` |
| refused: 400 `bad_request`, the existing answer; no message holds the value | `ErrInvalidLanguages` joined with `ErrBadRequest` |

The record's own `Validate()` runs before every write of it: on create (`insertShow`; dalgo2firestore
also runs it on inserts) and on an edit that leaves the record with languages (`writeShow`). The unit
tests' memory store runs it on Insert and Set as well.

A show stored before this slice has no field. It is not migrated: every answer gives it
`"languages": []` ("not set"), the filter never lists it, and an edit of its other fields keeps it
unset until an edit gives languages.

## 2. Writes

- `create_show`: optional `languages`.
- `edit_show`: optional `languages`, replacing the whole list. Plans only, like title, agenda and level:
  a show past planning is the unknown show's 404 (the existing edit rule). So a published show's
  languages are fixed at Publish.

## 3. Reads

`languages` is always present (never omitted, never null) on every `{show}` answer (`PlannedShow`:
create, edit, planning_shows, show_by_code, the dating routes, publish, cancel)
and on the public live answer's and the host board's `header` (`LiveHeader`). No public listing route
exists, so there is no public filter.

## 4. The filter

`GET planning_shows?spaceID=&language=`: one code, any case; only the shows whose languages contain
it; no match is `{"shows":[]}`; an unknown code is 400 `bad_request`, checked after the caller (a
stranger still gets the unknown show's 404).

In memory, not a query: the list is already 3 equality queries on `state`, at most 20 records each.
An `array-contains` on `languages` beside the `state` equality would need a new composite index
(`kind`/`state` + `languages` array) whose deployment is gated, for no saving at this size. The filter
runs before the calendar reads, so a filtered-out show costs no calendar read.

## 5. Read cost

| Case | Before | After |
|---|---|---|
| `planning_shows` | 3 queries + 1 calendar read per listed show | the same |
| `planning_shows&language=` | — | 3 queries + 1 calendar read per show that matches |
| create, edit, show_by_code, live | unchanged | unchanged |

## 6. Tests

- `dbo4askstage/languages_test.go`: every rule through `ShowDbo.Validate()`, normalising, the reads.
- `facade4askstage/languages_test.go`: every rule through both request DTOs' `Validate()`, the record
  `Validate()` through `insertShow` and `writeShow` with a bad record, create and edit round trips, the
  old-record default (written as a plain map, since the memory store runs `Validate`), the filter
  (any case, no match, unknown code, a stranger, no calendar read for a filtered-out show).
- `api4askstage/languages_test.go`: the same through the routes, and the contract goldens.
- `emulatortest`: `TestShowLanguagesMatchTheInMemoryDatabase` stores, edits and filters on the
  emulator through dalgo2firestore and compares with memory.
