# QnAStage marketing scouting

Read-only market scouting for QnAStage.tv: competitors, public complaints QnAStage can solve, and creators who run AMA / live Q&A / call-in shows (pilot candidates). Everything is public data with a source link. Counts are as displayed on the platform on the `as_of` date (YouTube shows rounded values, e.g. 16K is stored as 16000). Anything not confirmed is marked `unverified`.

The rules are simple: nobody is contacted from this repo, `outreach_status` changes only when Alexander does outreach, and no outreach copy is kept here.

## Layout
- `competitors/<id>.md`: one file per product.
- `complaints/<theme-id>.md`: one file per pain theme, listing every post found for it.
- `influencers/<id>.md`: one file per creator.
- `scouting/<YYYY-MM-DD>.md`: the daily scouting report (new finds, top 10, theme counts).
- `pricing/<topic>-<YYYY-MM>.md`: pricing analyses with dated sources; proposed prices are marked as proposals, never live.
- Dedup list of already-reported post URLs: kept by the scout outside the repo (`/workspace/qnastage/reported.md`).

## Front matter fields

### competitors
| field | meaning |
|---|---|
| id | file slug |
| name, url | product and main page |
| category | short type |
| pricing | published pricing as read on `last_checked` |
| overlap | high / medium / low overlap with QnAStage |
| stronger_than_qnastage / weaker_than_qnastage | lists |
| verdict | one-line take |
| sources | links used |
| first_seen, last_checked | dates (YYYY-MM-DD) |

### complaints
| field | meaning |
|---|---|
| id, theme | slug and theme name |
| severity | 1-5 for the theme (5 = blocks the show or loses the audience) |
| frequency | number of posts listed |
| platforms | where the posts were found |
| posts[] | `url`, `author`, `date` (UTC from the platform; Reddit shows relative ages only), `platform`, `severity` 1-5, `gist` |
| first_seen, last_checked | dates |

### influencers
| field | meaning |
|---|---|
| id, name | slug and display name |
| handles | per platform |
| platforms | where they stream / post |
| audience[] | `platform`, `count`, `source`, `as_of`, optional `note` |
| audience_band | by largest platform: `1k-50k` (target), `50k-100k` (only with strong signals), never over 100k |
| ama_evidence[] | `url`, `date`, `note`: public posts showing AMA / live Q&A / call-ins |
| contact_route | pointer only (e.g. "link in X bio"); never a message |
| timezone, region | IANA-style zone and Europe / Americas / LatAm / APAC / Africa |
| why_fit | why QnAStage fits them |
| priority | high / medium |
| top10_rank | 1-10 or null |
| outreach_status | `not_contacted` by default; changed only by Alexander |
| flags | brand-safety or verification notes |
| cohost_candidate, cohost_note | optional: `true` when the creator could also be hired to co-host or interview Alexander on his AMA show |
| first_seen, last_checked | dates |

### influencers with `role: cohost`
Paid co-host / interviewer candidates for Alexander's own AMA show (not pilot hosts; excluded from pilot counts). Files are named `cohost-<id>.md`. Fields: `id`, `name`, `role: cohost`, `cohost_candidate: true`, `track_record[]` (evidence links), `rates` (only as published, with source and date), `timezone`, `region`, `contact_route` (pointer only), `why_fit`, `outreach_status`, `flags`, `first_seen`, `last_checked`.
