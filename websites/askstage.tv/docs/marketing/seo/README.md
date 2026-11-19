# AskStage SEO placeholders — Opus handoff

Status: DRAFT OUTLINES ONLY. Final decisions, content writing, translations and implementation are reserved for Opus when the user resumes that work. These files are review scaffolding, not approved page copy or product specifications. No public routes, navigation, sitemap, build configuration or application behavior are changed.

User direction: “You can use Terra or Sol to create placeholders of the pages and links between them. Like outline suggested content plan and suggested links. Leave to opus final decisions and implementation”.

Prepared on 19 November 2026 by native Codex Sol on the local Mac. Base: `sneat-co/sneat-sites` main `14b9071db33b421015715c2f3250f0bf48d2560f`. Product/source and research evidence, including limits, is in [research and capability notes](research.md).

## Suggested acquisition journey

| Stage | Suggested connection | Observable good result to verify later |
| --- | --- | --- |
| Discover | Search → [small-audience guide](pages/first-live-qa-small-audience.md) or [format guide](pages/ticketed-livestream-vs-paid-questions.md) | Reader receives an actionable plan or understands what each paid format buys; no product capability is implied by the query. |
| Evaluate | Guide → [creator hub](pages/for-creators.md) | Reader can identify supported question/vote/moderation use cases and current limitations. |
| Understand | Hub → [live-Q&A workflow](pages/live-qa-platform.md) | Reader understands the organizer/audience flow and what is still restricted. |
| Consider action | Workflow → proposed `/shows/new` (sign-in expected) | Correct sign-in and return destination; future browser verification required. HTTP 200 alone does not verify activation. |
| Activate | Authenticated preparation → saved show → audience link | Future acceptance must prove a real saved show and a second participant submitting a typed question, host moderation and voting. This has NOT been verified by this SEO work. |
| Review | Host completes session → reviews actual attendance/questions | Proposed measurement, not a current analytics capability claim. |

If the reader takes no action, the guide must still be useful. Current marketing `data-host` buttons open an early-access dialog that collects nothing; they are not a verified lead or activation funnel. Do not silently replace them in this task.

## Linked page placeholders

Priority is qualitative editorial fit, not measured demand. Every path below is a proposal, not a route created by this branch.

| Order / gate | Brief | Proposed destination / decision |
| --- | --- | --- |
| Core hub | [For creators](pages/for-creators.md) | `/for-creators/` |
| Supported intent | [Live Q&A platform](pages/live-qa-platform.md) | Prefer improving `/how-it-works/`; `/live-qa-platform/` only with distinct intent. |
| Guide 1 | [First live Q&A with a small audience](pages/first-live-qa-small-audience.md) | `/guides/first-live-qa-small-audience/` |
| Guide 2 | [Ticketed livestream vs paid questions](pages/ticketed-livestream-vs-paid-questions.md) | `/guides/ticketed-livestream-vs-paid-questions/` |
| Optional guide | [Monetize a small audience](pages/monetize-small-audience.md) | `/guides/monetize-small-audience/`; assess overlap first. |
| GATED | [Paid live Q&A](pages/paid-live-qa.md) | `/paid-live-qa/`; audience monetization not verified available. |
| GATED | [Paid questions](pages/paid-questions.md) | `/paid-questions/`; distinguish async answers, priority and guaranteed answers. |
| GATED | [Ticketed live events](pages/ticketed-live-events.md) | `/ticketed-live-events/`; paid admission/access control not verified available. |
| Later / optional | [Comparisons and calculator](pages/future-tools.md) | Research candidates only; no final routes. |

Core links: guide ↔ relevant guide; guide → hub → workflow; hub → guides. Gated commercial briefs may inform future editorial decisions but must not become public “available now” pages. The existing [guide index source](../../../public/guides/index.html) is the eventual index entry, after approval.

## Route and overlap decisions for Opus

- Current articles use `/guides/<slug>/` backed by `public/guides/<slug>/index.html`; retain that convention rather than introduce `/blog/`. Existing navigation already exposes `/guides/`.
- Existing `/guides/live-ama-tips/` covers general preparation/during/after advice. Guide 1 must contribute a small-audience rehearsal, interest check and run sheet, or improve that article instead of duplicating it.
- Existing `/guides/set-a-measurable-ama-goal/` owns measurable AMA goals; link to it rather than repeat its four-session goal framework. Existing `/guides/regular-ama-grow-channel-faster/` owns recurring cadence; avoid growth guarantees.
- Existing `/guides/host-ama-youtube-live/` owns YouTube setup, and `/guides/bring-viewers-on-air-live-ama/` covers callers. New briefs must not imply public video availability from marketing illustrations.
- `/how-it-works/` already describes the workflow. Decide whether an improved page can own the live-Q&A platform intent before adding a competing landing page. `/for-your-audience/` remains the audience perspective; proposed creator hub is organizer-focused.

## Next implementation checklist — pending Opus decisions

1. Refresh the [current MVP handoff and launch gates](research.md#mvp-scope-reconciliation--19-november-handoff), product evidence and sources; approve which briefs become pages, which improve existing pages, and which remain gated. Canonical product plans stay in [backstage](https://github.com/sneat-co/backstage/blob/main/docs/askstage/PHASED_PLAN.md), not this marketing folder.
2. Approve English copy and truthful CTA behavior; only then translate naturally across current locales (`en`, `es`, `fr`, `de`, `pt-br`, `ru`). Preserve the build's translation guards.
3. Implement selected pages with unique title/description/canonical/social metadata; accurate WebPage or Article and Breadcrumb schema; no invented ratings, events, author credentials, dates, screenshots or claims.
4. Add contextual index, hub and article links; update sitemap only for real approved indexable marketing routes. Review unlisted show privacy separately; do not create an event sitemap from app records.
5. Run existing site tests/build plus targeted link/metadata validation. Inspect real desktop/mobile renders; each screenshot needs an expected-versus-observed sentence. Exercise real CTA/auth/persistence and a second participant, without payments or external costs.
6. Set an honest measurement baseline: Search Console access/indexing, impressions/clicks by page and country if available, consented marketing CTA events if approved, then independently verified activation. No baseline, keyword metrics or rank improvement is established here.

## Boundaries and handoff

These Markdown files live outside `public/`; the current build copies `public/` and generates locale output in `dist/`. No final articles, translations, tracking, dependencies, billing changes, deployment or main merge are authorized by this placeholder task. Main pushes auto-deploy. Keep the reviewed draft branch/worktree for Opus; a push to the draft branch is preservation, not publication or completed SEO delivery.

Verification and exact branch/SHA belong in the handoff message. Recheck this document's source snapshots before implementation; product behavior and competitor offerings can change.
