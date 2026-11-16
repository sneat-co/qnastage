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
| AskStage | By-code entry uses the actual room decision in a test-only adapter. The host passes and an ineligible viewer is refused. Go-live sends the granted deadline to the room and stream ports. End and its replay stop the stream and request room cleanup without changing the original end time. A later host entry is refused. |
| Meetingus | The real stage streamer sends the selected connected sessions, excludes revoked and ejected participants, stops on an empty or truncated selection, and refuses to start a replacement when an earlier stream fails to stop. A cancelled update still attempts cleanup. |

The host adapter connecting AskStage's room and stream ports to Meetingus
is still needed. The two suites exercise their respective components
through fakes. Sharing one show lifecycle across both components remains
an integration test for that adapter.

Repeated End currently requests a room retime using the current clock.
The provider retime contract accepts future deadlines only. A dedicated
terminal close and recovery path is needed so retries cannot move an
earlier close deadline out or lose cleanup after interruption.

Production route mounting, organizer and outsider policy, paid publication,
and live provider verification retain their separate approval gates.
