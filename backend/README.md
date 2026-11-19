# AskStage.tv backend

Go module `github.com/sneat-co/askstage/backend`.

The persisted extension id is `askstage` (see `const4askstage/module_id.go`), so
space-scoped data will live under `/spaces/{spaceID}/ext/askstage/...` once a
layout is approved and defined in `sneat-co/sneat-datatug`.

`askstageext.Extension()` is the entry point a Sneat host wires in; it registers
no routes and no delayers yet.

```sh
wb run -- go test ./...
```

## One host instance runs the streams

`facade4askstage.StreamCoordinator` keeps the running streams' state in process
memory: which show it streams, the adoption memory, and the lower third
(`SetStreamBanner`, studio-show-design A16). It assumes ONE host instance runs a
show's stream; a request served by another instance answers "stream not running"
(the banner is decoration and is never stored). Running several instances needs
the stream state moved out of process first: no architecture change is made for
Phase A.

`.wb-deps-policy.yaml` declares this module an `extension-implementation` for the
`sneat-co/cicd` storage driver boundary check.
