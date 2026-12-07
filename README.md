# AskStage.TV

AskStage.TV product implementation repo: the Go backend extension, the
Angular/Ionic frontend (the audience's show page), the marketing site, and the product's SpecsCore
specs. It is a Sneat extension whose stable internal extension id remains
`qnastage`. See [docs/branding-decision.md](docs/branding-decision.md).

Product docs — spec, architecture, decisions, storage sheets and plans — live in
[`sneat-co/backstage` `docs/qnastage/`](https://github.com/sneat-co/backstage/tree/main/docs/qnastage).

## Layout

```text
backend/          # Go module github.com/sneat-co/qnastage/backend
  qnastageext/    # Extension() — what a Sneat host wires in
  const4qnastage/ # ExtensionID and other constants
apps/qnastage-app/            # the askstage.tv web app (home: join a show by code)
apps/qnastage-app-e2e/        # Playwright smoke tests
libs/extensions/qnastage/runtime/
  src/lib/board/              # the page's version protocol (P0–P6), pure TypeScript
  src/lib/audience/           # the audience's show page at askstage.tv/show/{code}
spec/             # SpecScore features and ideas (index links to backstage docs)
```

> **Web UI:** follow the [Sneat web UI bible](https://github.com/sneat-co/sneat-specs/blob/main/standards/frontend-ux/README.md).

### The page's version protocol

`libs/extensions/qnastage/runtime/src/lib/board/board-sync.ts` implements page
rules P0–P6 of the storage sheets' Appendix P with an injected clock and
transport. `board-answers.ts` holds every answer shape in one file, to align
with the backend's read side in one edit. `board-sync.property.spec.ts` runs
it against a port of the reviewer's protocol simulator (`board-sim.testing.ts`)
and checks I1 (removed text never shown once the removal is seen), I2 (every
page converges) and I3 (hidden within one note delivery);
`BOARD_SIM_SEEDS=500` runs more schedules.

### Local preview

```bash
pnpm install
pnpm nx serve qnastage-app            # http://localhost:4341
# http://localhost:4341/k7f2xm?demo   an in-memory show (localhost only)
#   ?demo=empty|scheduled|paused|ended|notfound|hiding, &as=member for the composer
```

AskStage owns its [Firestore policy input](firebase/policy.json). It declares which extension paths are server-only and the index its show sweep needs. Product tests check both the backend query and the pinned Firebase deployment artifacts.

## CI

`.github/workflows/ci.yml` runs the dependency-direction check, the storage
driver boundary, the Firestore collections check against
`.firestore-collections.yaml`, strongo's Standard Go CI (lint · test · build,
auto-tags `backend/vX.Y.Z` on push to `main`) and a 100% statement coverage
gate, and the frontend's lint · test · build (Nx). `.github/workflows/specscore.yml`
lints `spec/`.

See [AGENTS.md](AGENTS.md) for the rules agents follow in this repo.
