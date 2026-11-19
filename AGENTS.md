# AI agent guidance

This is the **AskStage.tv product/app implementation repo**: a Sneat extension
with the extension id `askstage`. Build it against the shared platform standards.

Use the current Sneat repo split:

- `<id>`: product / implementation / app repo (this one).
- `ext-<id>`: public extension-definition repo, created only when another
  extension needs a contract.

## Where specs live

- **This repo, [`spec/`](spec/README.md):** SpecScore artifacts only AskStage
  owns — ideas (`spec/ideas/`), features (`spec/features/`) and plans
  (`spec/plans/`). Keep them lint-clean with `specscore spec lint` (the CI
  `SpecScore lint` workflow runs it).
- **`sneat-co/backstage`:** the root product Idea
  [`spec/ideas/askstage-tv.md`](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md),
  kept there with every other Sneat product's root Idea, and the narrative
  product docs in
  [`docs/askstage/`](https://github.com/sneat-co/backstage/tree/main/docs/askstage)
  (master brief, product spec, architecture, decisions, storage sheets, GTM and
  phased plans). Link to them; do not copy them here.
- **`sneat-co/videoroomius` (and the Meetingus port):** specs for the shared
  video and streaming layer other products reuse, such as rooms and the RTMP
  live stream. AskStage specs link to them rather than restating them.

SpecScore cannot resolve an Idea slug in another repository, so a relation to a
backstage Idea is written as a link in the Idea's Context, with
`Related Ideas` limited to Ideas in this repo.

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

## Money

Money movement (charges, refunds, payouts, wallets) belongs to Paymentus; consume its
public contract, never re-implement it here.
