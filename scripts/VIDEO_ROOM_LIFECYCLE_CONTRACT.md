# QnAStage terminal room close

> **Historical draft, not approved.** Ported from closed PR #63 (2026-11-16), written before the AskStage→QnAStage rename and the Studio redesign. Pull request numbers and commit SHAs below refer to that time. Re-check against the current code before relying on it.

Proposed follow-up to the [offline rehearsal](VIDEO_ROOM_REHEARSAL.md).
The show host ends a live video show once. The show keeps that original End
time, new entry stays refused, and cleanup of the room can finish even if the
host leaves. A repeated End or an authorized recovery run can make progress on
the same cleanup.

## Offline evidence

### QnAStage End

At `1e94ccfaaaa23c905073303fa0f51fa0c8aa69d1`, End commits before calling
either cleanup port. Its only room command is `ShowRoom.SetRoomClose`. It
truncates the stored End to a whole second, adds two seconds, and retimes only
while that deadline is in the future. At or after the deadline, the repeat
attempts stream stop and reports room closure as unconfirmed.
[#61](https://github.com/sneat-co/qnastage/pull/61) ·
[End](../backend/facade4qnastage/end.go) ·
[Cleanup](../backend/facade4qnastage/video.go)

The existing `TestEndVideoRetryAfterRoomDeadline` exercises the late replay.
A separate disposable QnAStage fixture tracked the accepted expiry. It
accepted go-live's +2h02m expiry and deliberately injected a refusal of the
+1m02s retime before applying it. At +1m02.001s, the expiry remained +2h02m
and replay returned the original End at +1m, retried stream stop, and issued
no room command. The fixture demonstrates a definite failure path. An
ambiguous retime error leaves the actual expiry uncertain.
[Checked-in replay test](../backend/facade4qnastage/video_rehearsal_test.go)

### Meetingus source and test receipt

At Sneat Work `bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1`, `Service.Retime`
requires a bound, opted-in product, a valid subject, a whole-second target
after the Unix epoch and strictly after now, at most 24 hours ahead, and a
current open gate before its existing close. The target may shorten the
prior deadline. An equal target returns without a provider call. A changed
target requires a successful provider expiry update and readback, then a
transaction that still finds the same open epoch. The Daily adapter validates
the target against its own clock, requires a live group-room profile, and
checks the complete profile in readback. The QnAStage fixture injected the
refusal at its fake port. Live shortening remains unverified.
[`Service.Retime`](https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/room4meetingus/retime.go#L15-L88) ·
[Retime input](https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/contract4meetingus/retime.go) ·
[`Client.SetRoomExpiry`](https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/daily4meetingus/client.go#L401-L446)

The shared closing lifecycle waits on outstanding creation claims.
`Service.cleanup` checks account and mode before provider calls. For an epoch
that may have a provider room, a successful delete must be followed by a
readback that confirms absence before close can finish. An epoch that never
claimed a room can finish without provider calls. The existing product-facing
lifecycle methods cover schedule changes, cancellations, and misconduct
revocation.
[Lifecycle port](https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/contract4meetingus/lifecycle.go) ·
[`Service.cleanup`](https://github.com/sneat-co/sneat-work/blob/bb73aaf355d05b42b0bb1786b0dec5679c9f6dd1/backend/pkg/extensions/meetingus/room4meetingus/lifecycle.go#L616-L675)

Seven focused tests passed in a disposable archive of that exact Sneat Work
revision with Go 1.27.4, the race detector, and in-process provider fakes:

- `TestRetimeRefusals`
- `TestRetimeProviderFailureStoresNothing`
- `TestRetimeEpochChangedMeanwhile`
- `TestCleanupFailuresAreRetried`
- `TestCleanupWaitsForAnUnknownCreate`
- `TestCleanupRefusesAnotherAccount`
- `TestEpochWithoutProviderRoomClosesWithoutProviderCalls`

From the archive's `backend` directory, set `GO_BIN` to Go 1.27.4 and use
cached dependencies:

```sh
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off GOWORK=off \
  wb run -- "$GO_BIN" test -mod=readonly -race -count=1 -v \
  ./pkg/extensions/meetingus/room4meetingus \
  -run '^(TestRetime(Refusals|ProviderFailureStoresNothing|EpochChangedMeanwhile)|TestCleanup(FailuresAreRetried|WaitsForAnUnknownCreate|RefusesAnotherAccount)|TestEpochWithoutProviderRoomClosesWithoutProviderCalls)$'
```

The separate #61 rehearsal pins Sneat Work
`c9a2165fe35a80a0d38f6bb7789622bec1cbc5d9` and runs the seven stream and
presence cases listed in [its harness](rehearse-video-room-offline.sh). The
two runs establish offline behavior at their respective pins. Live provider
shortening and close readback, the host adapter, and the proposed terminal
operation remain unverified.

## Proposed contract

Add one host-only terminal-close operation to the shared lifecycle boundary.
After the existing End window elapses, QnAStage can request cleanup for the
ended show's bound room epoch. The binding must identify the product, Space,
show occurrence, and expected Meetingus epoch. Meetingus resolves and checks
the provider room, account, and mode from that epoch. Every retry must target
the original binding, even when the occurrence now has a replacement epoch.
QnAStage supplies neither provider credentials nor provider room names.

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
a replacement epoch that appears before retry.
