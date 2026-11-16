# Offline video-room rehearsal

Run from this AskStage checkout with a clean Sneat Work checkout at
`c9a2165fe35a80a0d38f6bb7789622bec1cbc5d9` (PR 94). Use a local Go
toolchain and cached dependencies. The rehearsal passed with Go 1.27.4
and WB 0.205.3. Set `GO_BIN` and `WB_BIN` to the executable paths if
they differ from `go` and `wb` on PATH.

```sh
bash scripts/rehearse-video-room-offline.sh /path/to/sneat-work-checkout
```

The script checks the pinned Meetingus revision and the AskStage ancestry,
then runs both suites with race detection and module downloads disabled.
The AskStage prerequisites are PR 56 at `5da45fa6`, PR 52 at `9eb2e384`
and PR 53 at `e968a8b`. Both suites use in-process provider fakes and
their existing network guards.

| Suite | Verified behavior |
| --- | --- |
| AskStage | By-code entry uses the actual room decision in a test-only adapter. The host passes and an ineligible viewer is refused. Go-live sends the granted deadline to the room and stream ports. End replay retries the stream stop and reuses the original room deadline while it is still valid. A late replay reports unconfirmed room closure. A later host entry is refused. |
| Meetingus | The real stage streamer sends the selected connected sessions, excludes revoked and ejected participants, stops on an empty or truncated selection, and refuses to start a replacement when an earlier stream fails to stop. A cancelled update still attempts cleanup. |

The host adapter connecting AskStage's room and stream ports to Meetingus
is still needed. The two suites exercise their respective components
through fakes. Sharing one show lifecycle across both components remains
an integration test for that adapter.

The retime deadline is derived from the stored `endedAt`. The provider
retime contract accepts future deadlines only. If the stream stop and
room retime fail on End, then the retry arrives after that deadline,
AskStage retries the stream stop and reports room closure as unconfirmed.
It cannot confirm or close the room through the retime port at that point.

A narrow follow-up contract could be
`CloseRoom(ctx context.Context, show dal4askstage.ShowRef) error`. The
host adapter would bind the show to its active room epoch. The operation
would confirm the bound epoch is closed or already absent and remain
retryable if provider closure cannot be confirmed. Recovering cleanup
after a crash still requires the separately reviewed lifecycle design.

Production route mounting, organizer and outsider policy, paid publication,
and live provider verification retain their separate approval gates.
