# QnAStage video Start/End ordering

> **Historical draft, not approved.** Ported from closed PR #64 (2026-11-16), written before the AskStage→QnAStage rename and the Studio redesign. Pull request numbers and commit SHAs below refer to that time. Re-check against the current code before relying on it.

Proposed host contract for review. The host starts the show and gets Live when
the bound room has been retimed and stream start accepted. The host can End
while either call is outstanding. End keeps its first timestamp and refuses
new QnAStage admission. Cleanup can finish after the host leaves. Room and
stream cleanup may remain unconfirmed after End returns.

## Recorded failure

The validated F2 proof at
`/Users/alex/projects/.wb/reports/qnastage-start-end-order-1e94ccfa/proof.md`
used QnAStage [#61] at
`1e94ccfaaaa23c905073303fa0f51fa0c8aa69d1`. These are the two sequences
recorded by the in-process fakes.

```text
room.long.enter store.live room.short.enter room.short.apply stream.stop.apply End.return store.ended barrier.release room.long.apply stream.start.enter stream.start.apply Start.return
room.long.enter room.long.apply stream.start.enter store.live room.short.enter room.short.apply stream.stop.apply End.return store.ended barrier.release stream.start.apply Start.return
```

The test logs `store.live` after Start reaches the selected provider barrier
and the test reads Live. It logs `store.ended` after End returns and the test
reads back the ended show, controls and stamp. The tokens mark those readbacks.

In the first sequence the late retime replaced the 18:01:02 UTC deadline with
20:02:00 UTC and stale Start then launched the stream. In the second the short
deadline held and the earlier stream request applied after stop. Both left the
stream running with a 2h02m duration and returned stale Live. The show, controls
and stamp stayed exactly as End wrote them, including the 18:01:00 UTC End,
18:02:00 UTC count due time and `ending` stamp. Fresh Start after End was refused
without provider calls. These observations establish facade ordering with fakes.

## Boundaries at the source pins

- QnAStage [#62] at `719f56e1b624e70ff52b5b9c09c0759ab5149f5b`.
  `StartVideoShow` commits Live before retime and stream start. Its error path
  can still write `stream.lastError` after End. `endLive` commits the show,
  controls and stamp before `endVideo` runs. `RoomEntry` refuses an ended show.
  Keep the room attempt first while `truncate(EndedAt, 1s) + 2s` is in the
  future, and the independently attempted stop with its fresh 10-second
  `WithTimeout(WithoutCancel(ctx), ...)` budget. [Start and cleanup] · [End write] ·
  [Entry refusal] · [Cleanup-context test]
- Sneat Work `bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1`.
  `openGate` follows `RoomRecord.CurrentEpoch`; `liveAt` requires
  `GateOpen` before `ClosesAt`. `Service.Retime` takes a subject and future
  whole-second deadline. It returns early on equal stored time. Otherwise it
  calls `SetRoomExpiry` before rechecking the open epoch in its write transaction.
  The Daily adapter checks the live room profile and reads back the changed
  profile. A failed post-call check can leave a provider effect with no stored
  change, and a still-open same epoch can pass that check after QnAStage End.
  [Retime] · [Gate and lifecycle] · [Expiry adapter]
- At that same pin, `joinEpoch` can roll over through `createEpoch` to a
  distinct provider room and locator. `sweepEpoch` and `advance` address an
  explicit epoch. `beginClose` refuses entry at the gate and schedules cleanup.
  The closing due time honors outstanding creating/unknown create claims.
  `cleanup` checks account and mode before provider work and requires
  `CloseRoom` followed by `GetRoom` returning absent, or evidence the epoch
  never had a provider room. `finishClose` retires credentials before the gate
  is closed. The public `RoomLifecycle` methods cover schedule changes and
  misconduct revocation. [Epoch creation] · [Gate and lifecycle] · [Epoch sweep] ·
  [Room cleanup] · [Lifecycle port]
- The [#61 rehearsal] pins Sneat Work
  `c9a2165fe35a80a0d38f6bb7789622bec1cbc5d9`. At that pin,
  `OnAirLayout` reads the current gate, checks account/mode and deadline, and
  derives the on-air sessions. `StageStream.Start` stops tracked earlier rooms
  before starting. `run`, `stop` and `Ended` serialize calls and track rooms
  in memory. The retime/lifecycle pin lacks `stagestream.go`. At that pin,
  `LiveStreamer` has no stream readback. Daily
  addresses a fixed instance per room, posts mutations without automatic retry,
  and maps stop 404 to success. A fixed instance identifies the target. It
  supplies no ordering guarantee. Provider acceptance alone says the command
  was sent. [Layout] · [Stage stream] · [Stream port] · [Daily stream adapter]

## Proposed fence

1. **Bind and reserve.** The authorized host fixes the binding between the
   product, Space, show occurrence and original Meetingus epoch when Live
   commits, so End can recover it even before the first dispatch.
   Meetingus resolves the epoch's stored room, account and mode. Reserve one
   command at a time, first long retime, then stream start. Each reservation
   must commit with an authoritative read of the live QnAStage show and
   unended controls and a check of the bound, current, open epoch. The host
   needs a shared transaction boundary for those checks and the reservation.
   If it cannot prove that boundary or the binding, refuse dispatch. Keep
   provider I/O outside retriable transaction callbacks.
2. **End wins at commit.** The proposal extends the End transaction. Its
   terminal state write must close future reservations and make cleanup of the
   original binding durably discoverable in the same commit. The durable facts
   below remain pending owner approval. Every Start completion rechecks terminal state,
   expected epoch and command ownership before storing the long gate deadline,
   advancing, reporting Live, or writing a failure to the show. If End won
   before finalization, return a stale/invalid-state result and leave the End
   records intact. A pre-command reread leaves a gap between the read and
   dispatch and cannot retract a call
   already at the provider. A process mutex only orders one instance's calls.
   Restart loses its memory, replicas can race it, and an RPC timeout can
   release it while the provider still has work.
3. **Compensate on the original epoch.** An already reserved command may
   still apply. End can attempt its short retime and independent stop promptly,
   but those attempts cannot clear a competing command. After a late long
   retime settles, reassert the original End deadline only while it is future
   and only through an operation fenced to the original epoch. The current
   Subject-only `RoomTiming.Retime` follows `RoomRecord.CurrentEpoch` and
   cannot provide that guarantee. A separate epoch read can race a rollover.
   Verify provider expiry after settlement. The equal-time fast path cannot
   supply that readback. If epoch-fenced retime is unavailable or the deadline
   has passed, keep room cleanup pending for confirmed closure or absence on
   the original epoch. [#63's corrected close proposal] at
   `0197c16f943b0fb7f9cf686215f901d29dc7faa4` is pending.
   It would reuse Meetingus closing, sweep and credential retirement after
   the window, with ordinary End semantics. Following a late stream start,
   stop the original stream again after the start can no longer apply.
   Stream cleanup requires an ordered stop confirmation or authenticated,
   target-correlated evidence of termination ordered after the last possible
   start. Treat an early stop, an uncorrelated event, and room absence alone
   as insufficient to clear stream uncertainty. No stream readback or
   cancellation guarantee is established by these pins.
4. **Recover without retargeting.** A proven refusal before effect can settle
   the attempted command and permit an authorized retry while still Live.
   A timeout, lost or ambiguous response, ambiguous
   readback, or crash after reservation leaves it unresolved. An authorized
   retry or recovery worker reopens the same work, with bounded calls and
   backoff, and never replays an uncertain Start. Lease expiry permits another
   replica to investigate and retry approved cleanup. It proves neither that
   the former owner stopped sending nor that the provider finished. Keep
   cleanup pending until evidence rules out a later effect or establishes
   an ordered terminal result. An accepted Start can return Live after the
   final fence check, with the dispatch still tracked if its effect could
   arrive later. Any further Start after an ambiguous stream result needs
   settlement and confirmed stop first, plus a fresh authorized request
   carrying the stream target. Repeated End returns the original End. If
   the current epoch becomes a replacement, stale Start stops progressing
   and cleanup addresses the old epoch only when its identity remains
   provable. A missing historical binding or account/mode mismatch stays
   unconfirmed. A replacement's own authorized start must wait for any
   earlier stream that could still be running to be confirmed stopped.

## Minimal durable facts, pending owner approval

QnAStage's End state and timestamp already decide terminal intent. Its room
field and stream bookkeeping carry no epoch reservation or command outcome.
Meetingus' current pointer can move. The gate's provider claim covers room
creation, and `Cleanup.GoneAt` covers room absence. Neither accounts for a
retime or stream start still able to apply.

Propose retaining the original epoch reference for the show and one bounded
command slot on that epoch holding the command kind, owner/generation,
claim deadline and whether dispatch can still take effect. Treat it as
possibly dispatched from the reservation commit, including a crash before
the call is recorded. Track room and stream cleanup pending independently,
with a conditional cleanup claim and retry due time.
Prefer embedding in the existing owning records and reusing the Meetingus
epoch sweep entry for discovery. QnAStage's `SweepAt` serves counting and
is cleared after it. The epoch work entry must survive until both pending
items settle, including if room close finishes first. Reserve before dispatch,
clear each item only on matching-generation evidence, and retain the original
binding through authorized retries. A stale worker may supply evidence for
its own command, but cannot finalize newer work. Recovery never needs the
ingest URL, stream key or provider credentials in stored facts. This is
bounded per occurrence/epoch and touched by host actions and recovery only.
Exact placement, transaction wiring, evidence requirements and recovery
ownership require owner approval.

## Acceptance sequences

- Ordinary Start commits Live → long retime and confirmation → stream start
  accepted → return Live. Preserve the 120-minute grant and 2h02m provider
  duration. Fresh End refuses subsequent Start and preserves its original
  timestamp on repeat.
- Reserve long retime → End → release. Never dispatch stale
  stream start. Refuse stale Start and verify the reasserted short deadline
  or confirm old-room closure after the window through the reviewed close path.
- Reserve stream start → End and early stop → release. Refuse
  stale Start and require a subsequent ordered stop on the original stream.
- Definite retime refusal sends no stream command. Definite stream refusal
  preserves the existing failure result while still live. Either refusal
  racing End leaves End records intact. A cancelled or failed End retime
  still gives stop its own budget.
- Lose the Start reply or crash before recording it. Resume from another
  replica. A duplicate cannot dispatch Start or claim completion from a
  pre-settlement stop. Lose a cleanup reply or readback and keep that item
  pending until an authorized retry obtains ordered confirmation. Repeat
  End without changing the timestamp. Install a replacement before recovery
  and assert every cleanup call still targets the original epoch. An
  unverifiable old binding issues no provider call.

[#61]: https://github.com/sneat-co/qnastage/pull/61
[#62]: https://github.com/sneat-co/qnastage/pull/62
[Start and cleanup]: https://github.com/sneat-co/qnastage/blob/719f56e1b624e70ff52b5b9c09c0759ab5149f5b/backend/facade4qnastage/video.go#L112-L229
[End write]: https://github.com/sneat-co/qnastage/blob/719f56e1b624e70ff52b5b9c09c0759ab5149f5b/backend/facade4qnastage/end.go#L33-L114
[Entry refusal]: https://github.com/sneat-co/qnastage/blob/719f56e1b624e70ff52b5b9c09c0759ab5149f5b/backend/facade4qnastage/room_entry.go#L101-L142
[Cleanup-context test]: https://github.com/sneat-co/qnastage/blob/719f56e1b624e70ff52b5b9c09c0759ab5149f5b/backend/facade4qnastage/video_cleanup_context_test.go#L28
[Retime]: https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/room4meetingus/retime.go#L15-L89
[Gate and lifecycle]: https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/room4meetingus/lifecycle.go#L40-L187
[Expiry adapter]: https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/daily4meetingus/client.go#L401-L447
[Epoch creation]: https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/room4meetingus/enter.go#L481-L582
[Epoch sweep]: https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/room4meetingus/lifecycle.go#L370-L459
[Room cleanup]: https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/room4meetingus/lifecycle.go#L616-L675
[Lifecycle port]: https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/contract4meetingus/lifecycle.go#L76-L102
[#61 rehearsal]: VIDEO_ROOM_REHEARSAL.md
[Layout]: https://github.com/sneat-co/sneat-work/blob/c9a2165fe35a80a0d38f6bb7789622bec1cbc5d9/backend/pkg/extensions/meetingus/room4meetingus/stagestream.go#L95-L187
[Stage stream]: https://github.com/sneat-co/sneat-work/blob/c9a2165fe35a80a0d38f6bb7789622bec1cbc5d9/backend/pkg/extensions/meetingus/room4meetingus/stagestream.go#L189-L329
[Stream port]: https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/provider4meetingus/stream.go#L223-L251
[Daily stream adapter]: https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/daily4meetingus/stream.go#L44-L208
[#63's corrected close proposal]: VIDEO_ROOM_LIFECYCLE_CONTRACT.md
