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

Every page whose URL carries an ID or code lives under a directory prefix: `/show/{code}`, `/studio/show/{code}`; never a bare `/{id}` at the root. Founder, 2026-11-19: "All pages that have ID should have dir prefix. show, room, etc." A participant's URL does not change when they move between rooms (backstage, on air, follow-up): they stay on `/show/{code}`, and a refresh lands wherever they are currently assigned. Founder, 2026-11-19: "I'd expect user to remain on show page and transition between room transparently." No redirects for legacy paths: a URL change is a clean cut. Founder, 2026-11-19: "No redirects anywhere". That applies to legacy paths only; a convenience redirect is allowed. Founder, 2026-11-19: "No, /show/ should redirect to /shows/ - it's not legacy support -its UX for convinience" and "/show also redirects to /shows/". Founder, 2026-11-19: "Rule: canonical is /shows/", choosing "/shows, /show and /show/ all redirect (308) to /shows/; the Find-a-show page lives at /shows/." So the shows page's canonical URL is `/shows/`, with the trailing slash, and it is served as the app document. `/shows`, `/show` and `/show/` answer 308 to `/shows/` at the edge (`websites/qnastage.tv/worker/dispatch.mjs`), keeping the query string; these are the only convenience redirects. The edge forwards `/shows/` to the app worker as its `/app/shows` document, so it works with any app release. In the app, `QnastageUrlSerializer` (`apps/qnastage-app/src/app/app-router.ts`) reads `/shows/` as the `shows` route and writes it back as `/shows/`, so links, in-app navigation and the address bar after boot all say `/shows/`; write links as `/shows` (the serializer adds the slash). `/shows/` is not a per-show page, so it carries no `noindex`. The management area is Studio (founder, 2026-11-19: "yes, /stuidio/show/id is the url for managing a show. We don't need redirects - clean cut"; AP-1): `/studio` (My shows, with an "Open a show by code" entry that replaces `/host`), `/studio/show/new`, `/studio/show/{code}` (the planned page for a plan, the host dashboard otherwise) and `/studio/show/{code}/edit`. `/host`, `/host/{code}`, `/shows/new` and `/show/{code}/edit` are gone, with no redirects. The private follow-up room is embedded in `/show/{code}`; `/follow-up/{code}` is gone. `/shows/` is "Find a show", a code entry (AP-2). Every static path word must fail the show-code pattern (a vowel, or a length other than 6); `static-segments-never-codes.spec.ts` checks the registered routes.

## Money

Money movement (charges, refunds, payouts, wallets) belongs to Paymentus; consume its
public contract, never re-implement it here.
