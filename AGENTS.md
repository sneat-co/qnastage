# AI agent guidance

This is the **AskStage.TV product/app implementation repo**: a Sneat extension
whose stable internal extension id remains `qnastage` (see [docs/branding-decision.md](docs/branding-decision.md)). Build it against the shared platform standards.

Use the current Sneat repo split:

- `<id>`: product / implementation / app repo (this one).
- `ext-<id>`: public extension-definition repo, created only when another
  extension needs a contract.

Product docs (spec, architecture, decisions, storage sheets) live in
[`sneat-co/backstage` `docs/qnastage/`](https://github.com/sneat-co/backstage/tree/main/docs/qnastage).
Link to them; do not copy them here.

## Building UI (forms, pages, screens, modals, wizards)

> **Web UI:** follow the [Sneat web UI bible](https://github.com/sneat-co/sneat-specs/blob/main/standards/frontend-ux/README.md).

Before and while writing UI components, work through the **screen-flow checklist**:
https://github.com/sneat-co/sneat-specs/blob/main/standards/frontend-ux/flows.md
(building-block docs — cards/buttons/lists/forms/modals/states/page-layout — live
alongside it). If the `ui-flow` skill is available, invoke it.

Key rules:
- A screen isn't done until its **entry** (what links here) and **exit** (where it
  sends the user) are wired to real screens. Map the flow before building.
- After a successful **create**, redirect to the new entity's **details** page
  (using the returned id, with `replaceUrl`) — unless explicitly told otherwise.
- Don't leave orphan pages, silent failures, or disconnected wizard steps.

## Extension standards

Backend wiring, frontend apps, and UX:
https://github.com/sneat-co/sneat-libs/blob/main/docs/extension-standards/README.md

## Storing data

Read the data storage principles before adding or changing any stored record, collection
or document path: https://github.com/sneat-co/sneat-specs/blob/main/standards/data-storage-design.md
CI (`firestore-collections`) fails on a Firestore path that is not in the generated
`.firestore-collections.yaml`; new paths are defined in sneat-co/sneat-datatug first. When it
fails, its message is the instruction to follow: add the definition there, get the owner's
approval of the layout, regenerate the snapshot. Never edit the snapshot by hand or work around
the check (it fails closed on keys it cannot follow, such as a constructor called through a func
value or a helper that builds from a field).

## Routing and URLs

Never put raw Space IDs in public or Studio URLs — always address Ask pages by their claimed `{handle}` (backed by the `slugs` handle record mapping `handle -> spaceID`). Every page whose URL carries a handle, slug, or code lives under a directory prefix; never a bare `/{id}` at the root.

Public URLs (CTA-first, zero Space IDs, clean cut dropping `/show/*`):
- `/ask/{handle}` — creator's permanent Ask page (`/ask/{handle}/` 301-redirects to `/ask/{handle}`).
- `/ask/{handle}/{slug}` — audience show page (`{slug}` defaults to `YYYY-MM-DD`, editable and unique per page). A participant stays on this URL as they transition between rooms (backstage, on air, private follow-up).
- `/ask/{handle}/live` — dynamic CTA shortcut to the creator's currently live public show (reserved slug `live`).
- `/ask/{handle}/next` — dynamic CTA shortcut to the creator's next upcoming public show (reserved slug `next`).
- `/ask/{handle}/{slug}/q/{questionID}[/{qSlug}]` — public aired question page.
- `/shows/` — public directory ("Find a show", canonical trailing slash); `/shows`, `/show`, and `/show/` convenience-redirect (308) to `/shows/` at the edge (`websites/qnastage.tv/worker/dispatch.mjs`), keeping the query string. In the app, `QnastageUrlSerializer` (`apps/qnastage-app/src/app/app-router.ts`) reads and writes `/shows/`.
- Clean cut (no legacy redirects): `/show/{code}`, `/show/{code}/q/...`, `/studio/show/*`, `/host`, `/host/{code}`, `/shows/new`, `/show/{code}/edit`, and `/follow-up/{code}` are gone and return 404.

Studio URLs (host-only, zero Space IDs, `noindex`):
- `/studio` — All Ask pages dashboard (unclaimed legacy pages prompt inline to claim a handle before planning shows).
- `/studio/p/{handle}` — One Ask page workspace.
- `/studio/p/{handle}/new-show` — Plan a show (autofills editable `YYYY-MM-DD` slug).
- `/studio/p/{handle}/{code}` — Planned page (while planning) or host dashboard.
- `/studio/p/{handle}/{code}/edit` — Edit show plan (including editable slug).

Every static path word must fail the 6-character vowel-free show-code pattern; `static-segments-never-codes.spec.ts` checks the registered routes.

## Money

Money movement (charges, refunds, payouts, wallets) belongs to Paymentus; consume its
public contract, never re-implement it here.
