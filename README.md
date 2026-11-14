# AskStage.tv

AskStage.tv product implementation repo: the Go backend extension and the
product's SpecScore specs. It is a Sneat extension with the extension id
`askstage`.

Product docs — spec, architecture, decisions, storage sheets and plans — live in
[`sneat-co/backstage` `docs/askstage/`](https://github.com/sneat-co/backstage/tree/main/docs/askstage).

## Layout

```text
backend/          # Go module github.com/sneat-co/askstage/backend
  askstageext/    # Extension() — what a Sneat host wires in
  const4askstage/ # ExtensionID and other constants
spec/             # SpecScore features and ideas (index links to backstage docs)
```

This is a scaffold: there is no product code, stored record, Firestore path or
endpoint yet.

## CI

`.github/workflows/ci.yml` runs the dependency-direction check, the storage
driver boundary, the Firestore collections check against
`.firestore-collections.yaml`, strongo's Standard Go CI (lint · test · build,
auto-tags `backend/vX.Y.Z` on push to `main`) and a 100% statement coverage
gate. `.github/workflows/specscore.yml` lints `spec/`.

See [AGENTS.md](AGENTS.md) for the rules agents follow in this repo.
