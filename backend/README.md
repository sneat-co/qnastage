# AskStage.tv backend

Go module `github.com/sneat-co/askstage/backend`.

The persisted extension id is `askstage` (see `const4askstage/module_id.go`), so
space-scoped data will live under `/spaces/{spaceID}/ext/askstage/...` once a
layout is approved and defined in `sneat-co/sneat-datatug`.

`askstageext.Extension()` is the entry point a Sneat host wires in; it registers
no routes and no delayers yet.

```sh
go test ./...
```

`.wb-deps-policy.yaml` declares this module an `extension-implementation` for the
`sneat-co/cicd` storage driver boundary check.
