# AMAStage.tv backend

Go module `github.com/sneat-co/amastage/backend`.

The persisted extension id is `amastage` (see `const4amastage/module_id.go`), so
space-scoped data will live under `/spaces/{spaceID}/ext/amastage/...` once a
layout is approved and defined in `sneat-co/sneat-datatug`.

`amastageext.Extension()` is the entry point a Sneat host wires in; it registers
no routes and no delayers yet.

```sh
wb run -- go test ./...
```

## One host instance runs the streams

`facade4amastage.StreamCoordinator` keeps the running streams' state in process
memory: which show it streams, the adoption memory, and the lower third
(`SetStreamBanner`, studio-show-design A16). It assumes ONE host instance runs a
show's stream; a request served by another instance answers "stream not running"
(the banner is decoration and is never stored). Running several instances needs
the stream state moved out of process first: no architecture change is made for
Phase A.

`.wb-deps-policy.yaml` declares this module an `extension-implementation` for the
`sneat-co/cicd` storage driver boundary check.

## Narrow before the write (L68)

When a guest withdraws broadcast consent, the host takes a guest off stage
or removes them, or a call-in turn ends (the host's stop or the caller's
leave), the step first asks `Options.RoomNarrowing` (the host binds it to
Meetingus `room4meetingus.Service.NarrowNow` for the show's subject) to stop
the guest sending and viewers receiving them, and only then writes. A
narrowing error is logged; the write always goes ahead. A failed withdrawal,
off-stage or call-in end write answers the same error as before and, with
`Options.NarrowRetry` (`facade4amastage.NewDelayedNarrowRetry(queue)`,
registered once with the host's delayed functions under
`amastage-narrow-retry`; `amastageext.NewRuntime` binds it to its lazy
`Runtime.Facade`, so a task runs on a cold instance), enqueues a bounded
retry (10 attempts, 1 s doubling to 1 min) that narrows again and re-runs the
step until it lands, is already applied, or is superseded (a newer stage
revision; consent given again). A failed enqueue of the next attempt fails
the task, so the queue redelivers that same attempt (bounded then by the
host queue's own retry limit). Guest removal narrows but is not retried.
Nothing new is stored. Both ports nil: behaviour as before.

Accepted gap (i), founder ruling L68: until the write lands, storage still
says the old thing, so a rejoining guest may be issued a sending entry from
the stale state. Each retry attempt narrows again, which revokes a re-entered
session too; the gap ends when the write lands. Details: `facade4amastage/narrow_first.go`.
