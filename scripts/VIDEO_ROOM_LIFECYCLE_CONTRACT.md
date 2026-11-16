# AskStage terminal room close

Proposed follow-up to the [offline rehearsal](VIDEO_ROOM_REHEARSAL.md).
The show host ends a live video show once. The show keeps that original End
time, new entry stays refused, and cleanup of the room can finish even if the
host leaves. A repeated End or an authorized recovery run can make progress on
the same cleanup.

## Offline evidence

AskStage draft [#61 at `1e94ccfa`](https://github.com/sneat-co/askstage/pull/61)
commits End before calling either cleanup port. Its only room command is
`ShowRoom.SetRoomClose`. It requests the whole-second deadline derived from the
stored End plus two seconds, and sends that request only while the deadline is
in the future. At or after the deadline, the repeat still attempts stream stop
and reports room closure as unconfirmed. [End](../backend/facade4askstage/end.go)
and [room and stream cleanup](../backend/facade4askstage/video.go).

The existing `TestEndVideoRetryAfterRoomDeadline` exercises the late replay.
A stateful in-process fake in a disposable copy of that revision also tracked
the accepted expiry separately from attempted retimes. It accepted go-live's
expiry at +2h02m, rejected the short retime at +1m02s before applying it, and
retained +2h02m after replay at +1m02.001s. The repeat returned the original
stored End at +1m, retried stream stop, and issued no further room command.
This shows a possible failure path with a definite refusal. An ambiguous
retime error can leave the actual expiry uncertain.
[Existing fixture](../backend/facade4askstage/video_rehearsal_test.go).

Meetingus `RoomTiming.Retime` serves open rooms and accepts future deadlines.
The shared lifecycle already moves a gate through closing to closed, waits for
unresolved creation, and closes the bound provider room. Provider cleanup
checks the account and mode and confirms absence through readback before
finishing the epoch. The existing product-facing lifecycle methods are for
schedule changes, cancellations, and misconduct revocation.
[Timing port](https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/contract4meetingus/retime.go)
· [Lifecycle port](https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/contract4meetingus/lifecycle.go)
· [Shared close implementation](https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/room4meetingus/lifecycle.go).

## Proposed contract

Add one host-only terminal-close operation to the shared lifecycle boundary.
After the existing End window elapses, AskStage can request cleanup for the
ended show's bound room epoch. The binding must identify the product, Space,
show occurrence, and expected Meetingus epoch. Meetingus resolves and checks
the provider room, account, and mode from that epoch. Every retry must target
the original binding, even when the occurrence now has a replacement epoch.
AskStage supplies neither provider credentials nor provider room names.

| Outcome | Required behavior |
| --- | --- |
| Closed or absent | Succeed idempotently when the bound epoch is already closed, authoritative records establish it never had a provider room and no creation is pending, or the existing close flow confirms provider absence and finishes the epoch. |
| Unconfirmed | Keep cleanup pending on a timeout, ambiguous delete or readback, account or mode mismatch, unresolved creation, or an unverifiable binding. A successful delete response alone does not prove absence. |
| Replacement epoch | Leave it untouched. Clean up the earlier epoch only if its own binding remains provable. An unknown historical binding stays unconfirmed. |

Use the existing closing transition, cleanup queue, and credential retirement
path. The terminal operation ends a completed show's room without reopening it
or extending any expiry. It carries ordinary End semantics, distinct from
schedule cancellation and misconduct revocation. Stream stop remains a
separately retryable operation. The show keeps its existing End result when
room cleanup is pending.

## Review before implementation

The exact host binding, the fence against in-flight Start or retime commands,
retry ownership, and recovery after a crash still need design review. Any new
stored field, stored state meaning, or change to the show response requires the
applicable owner approval. The proposed close must first be tested with fakes
for confirmed absence, lost close or readback responses, pending creation, and
a replacement epoch that appears before retry. The offline evidence here covers
the gap and the underlying Meetingus primitives.
