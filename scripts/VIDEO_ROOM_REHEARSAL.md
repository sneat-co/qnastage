# Offline video-room rehearsal

Run from this AskStage checkout with a clean Sneat Work checkout at
`c9a2165fe35a80a0d38f6bb7789622bec1cbc5d9` (PR 94). Use a local Go
toolchain and cached dependencies. The rehearsal passed with Go 1.27.3
and WB 0.198.2-0.20261026222608-a55ab155d223. Set `GO_BIN` and `WB_BIN`
to the executable paths if they differ from `go` and `wb` on PATH.

```sh
bash scripts/rehearse-video-room-offline.sh /path/to/sneat-work-checkout
```

The script checks the pinned Meetingus revision and requires both AskStage
PR 58 at `3f89a02e` and PR 60 at `72760cc7` in the checkout's history.
It runs all three suites with race detection and module downloads disabled.
They use in-process provider fakes and their existing network guards.

| Suite                     | Verified behavior                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| AskStage HTTP             | The actual `room_enter` handler resolves the code and forwards the request ID. A fake at the host boundary calls the real room eligibility decision in a read transaction. During the show, the organizer receives only a synthetic pass and an outsider receives `not_found`. After HTTP End, the organizer receives `ended` while the outsider still receives `not_found`. Anonymous entry is rejected before the room call. The existing HTTP cases check admitted, refused, and pending shapes and exact private, no-store 503 responses for malformed shapes. |
| AskStage facade and clock | Go-live sends the granted deadline to the room and stream ports. End requests a room retime before a slow stop can consume the available time. Either port can return a failure while the other is still attempted. Replay within the original deadline repeats that retime and retries the stop. A late replay retries the stop and reports unconfirmed room closure. The HTTP journey also exercises the fixed deadline and the late replay.                                                                                                                     |
| Meetingus                 | The real stage streamer sends the selected connected sessions, excludes revoked and ejected participants, stops on an empty or truncated selection, and refuses to start a replacement when an earlier stream fails to stop. A cancelled update still attempts cleanup.                                                                                                                                                                                                                                                                                            |

The host adapter connecting AskStage's room and stream ports to Meetingus
is still needed. The two suites exercise their respective components
through fakes. Sharing one show lifecycle across both components remains
an integration test for that adapter.

The retime deadline is derived from the stored `endedAt`. The provider
retime contract accepts future deadlines only. The End transaction or
the retime call itself can consume that window. If retime fails and a
retry arrives after the deadline, AskStage retries the stream stop and
reports room closure as unconfirmed. The retime port cannot confirm or
close the room at that point.

A narrow follow-up contract could be
`CloseRoom(ctx context.Context, show dal4askstage.ShowRef) error`. The
host adapter would bind the show to its active room epoch. The operation
would confirm the bound epoch is closed or already absent and remain
retryable if provider closure cannot be confirmed. Recovering cleanup
after a crash still requires the separately reviewed lifecycle design.

The synchronous room retime and the subsequent stream stop share the
End request context. A retime that runs until cancellation can leave the
stop with an exhausted context. Before mounting, bound the retime and
verify that stream cleanup gets its own bounded opportunity to run.

A pending Start can commit the live state before End, then send its
longer room deadline or stream start after End commits and attempts
cleanup. The host integration needs to fence Start and End at the
provider-command boundary before mounting.

Production route mounting, organizer and outsider policy, paid publication,
and live provider verification retain their separate approval gates.

## Browser access loss and recovery

From the AskStage repository root, install the frozen workspace dependencies
and the workspace Playwright version's Chromium. Build and run the rehearsal
from the same checkout.

```sh
wb run -- pnpm exec nx run askstage-app:build:production --stats-json
wb run -- node scripts/test-room-access-loss.cjs
```

The script serves the production browser bundle on an ephemeral loopback
port under `/app/`, through the same prefix handler in
`deploy/askstage-app/worker.mjs`. A root-base build is refused. It reads the host-board and public-board HTTP fixtures in
`backend/api4askstage/testdata/contract` and intercepts Firebase Auth and
AskStage API calls with synthetic responses. Build statistics identify the
lazy Daily SDK chunk. The test serves a synthetic SDK in its place and runs
the shipped room component and Daily adapter against a browser-generated
track. Unmapped HTTP requests and all WebSocket connections are blocked.

The browser checks that a 503 keeps the joined room and track active, a 403
removes the room and ends the track, and restored access leaves the room
closed across another poll. Opening the panel alone sends no admission
request. The next explicit Join sends a fresh request and starts a new track.
The script reports the browser and build hashes. Rapid same-turn
authentication transitions are covered by the room component unit tests.
