# Backend slice 10: plan (show languages; the organiser list is filtered in the browser)

Why: the owner, 2026-11-16: "Show must have language settings and be filterable by language (slice
[]string field)"; the owner shape: the organiser list is filtered in the BROWSER, no Firestore query or index on the field. One new field on the show record; no new collection, document path, index or query.

## 1. The field

`spaces/{space}/ext/askstage/shows/{showID}` gets `languages`: a list of lower-case ISO 639-1 codes
(the base of a BCP 47 tag: "en", "de", "pt"), 1 to 3, no repeats, in the order given; the first is
the primary language. The planned and the published show are the same record, so the field reaches
both.

| Rule | Where |
|---|---|
| 1 to 3 codes (`MinShowLanguages`, `MaxShowLanguages`), each on the fixed allow-list (`ShowLanguageCodes`, the 183 current ISO 639-1 codes, lower case only), none repeated | `dbo4askstage/languages.go`: `ValidateShowLanguages`, called by `ShowDbo.Validate()`, `CreateShowRequest.Validate()` and `EditShowRequest.Validate()` |
| lower-case and drop repeats (first kept, order kept) before validating | `NormalizeShowLanguages`, called by CreateShow and EditShow |
| left out on create: the creator's interface language (`Caller.InterfaceLanguage`, from the first tag of Accept-Language, region cut) when it is on the allow-list, else `["en"]` (`DefaultShowLanguage`) | `DefaultShowLanguageFor`, called by `CreateShowRequest.normalized`; `api4askstage.interfaceLanguage` reads the header |
| refused: 400 `bad_request`, the existing answer; no message holds the value | `ErrInvalidLanguages` joined with `ErrBadRequest` |

The record's own `Validate()` runs before every write of it: on create (`insertShow`) and on an edit that leaves the record with languages (`writeShow`). Neither
dalgo2firestore nor dalgo2memory calls a record's `Validate()` on writes, so these two calls are the
only enforcement on the record; they must stay.

A show stored before this slice has no field. It is not migrated: every answer gives it
`"languages": []` ("not set"), and an edit of its other fields keeps it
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

## 4. No filter on the server

`planning_shows` stays an unfiltered list: no `language` parameter. The browser filters the list it
already has by each show's `languages`. No query, index or `array-contains` on the field.

## 5. Read cost

Unchanged for every route: `planning_shows` is 3 queries + 1 calendar read per listed show.

## 6. Tests

- `dbo4askstage/languages_test.go`: every rule through `ShowDbo.Validate()`, normalising, the reads.
- `facade4askstage/languages_test.go`: every rule through both request DTOs' `Validate()`, the record
  `Validate()` through `insertShow` and `writeShow` with a bad record, create and edit round trips, the
  old-record default (written as a plain map, since a record with no languages is refused by `Validate`),
  the interface-language default.
- `api4askstage/languages_test.go`: the same through the routes, the Accept-Language default, and the contract goldens.
- `emulatortest`: `TestShowLanguagesMatchTheInMemoryDatabase` stores, edits and lists on the
  emulator through dalgo2firestore and compares with memory.
