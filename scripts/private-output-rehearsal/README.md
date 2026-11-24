# Check two private broadcast outputs

This rehearsal follows a host and two consented synthetic callers from an on-air show into a shared private follow-up for the callers. The host remains on air. Each caller keeps their own camera and microphone running through the transfer.

## Executed offline

From the repository root, use Python 3.11+, FFmpeg/FFprobe with H.264, AAC, VP9 and Opus, Go with the repository dependencies available locally, and Chrome with the repository's Playwright dependency. Use a fresh path for every receipt and input folder.

```sh
python3 -B scripts/private-output-rehearsal/rehearse.py dry-run /private/tmp/qnastage-two-output.json
python3 -B scripts/private-output-rehearsal/rehearse.py prepare-inputs /private/tmp/qnastage-test-cameras
node scripts/private-output-rehearsal/check_devices.cjs /private/tmp/qnastage-test-cameras
```

The tagged Go test reads the organizer board, selects both on-air handles, submits one group transfer at second 3 of the fixture clock, and verifies that both invitations refer to the same room. The local mixer uses that before/after membership. Two receivers on independent loopback sockets capture its output and separately transcode their own replay. The receipt includes both listener closures, SHA-256 values, detection counts, negative controls and temporary media deletion. The Chromium check opens a browser process per participant and measures its actual camera pixels and microphone spectrum before and after second 3. Both commands close their own browsers and listeners. Remove the ten generated device files and their directory after inspection.

## Planned downstream acceptance (unexecuted)

Use the organizer’s primary target for **A** and the secondary target for **B**. In the private operator receipt, pair each target with its downstream event and bound ingest identity. If the authorized targets are two YouTube broadcasts, check that both the broadcast IDs and their bound live stream IDs differ. Two event pages can share one ingest. The 19 November 2026 02:12 Dublin preflight had neither private target configured. Obtain the two verified bindings before the real run. Keep credentials out of the receipt.

| Scanner input | Independent observation |
| --- | --- |
| `a-live` | Watch A’s private live event on its destination player and capture that player’s picture and audio. |
| `b-live` | Open B’s private live event in a separate viewer and capture B’s picture and audio. |
| `a-replay` | After End, reopen A’s saved archive at the destination and collect its picture and audio. |
| `b-replay` | After End, reopen B’s saved archive at the destination and collect its picture and audio. |

Associate each capture hash and measured transfer boundary with its event and observation type. A local encode of a live capture exercises the offline scanner only. A missing binding, inaccessible replay or unaligned observation leaves that part of G13 open.

1. Use two separately authorized **private** destination events with private replay enabled. Check both downstream identities, visibility and recording settings first. Launch a fresh browser process/profile per participant with the matching fake camera and microphone files. The browser check above contains the exact Chromium flags. Use the public host, callers A and B, and the guest and assigned staff member in their normal signed-in QnAStage flows. Use the five device pairs generated together for this run. Keep private URLs, tokens, destination keys and profiles out of receipts.
2. In the organizer dashboard, select the two destinations and start the show. Have both callers consent and join the stage. Use independent viewers of the respective downstream broadcasts to capture audio and video locally. Start the measured window after the guest and staff have joined the first private room. Confirm their own markers independently inside that room. On both public outputs verify the host and both on-air callers before the timed transfer.
3. Use the follow-up board to select both callers, choose one private room and submit one group transfer. Record the confirmed product action time against a common reference visible in each capture, including replay. Keep the before/after capture continuous. Bound each output's latency from independent synchronization evidence. If the boundary cannot be located to a frame, record the uncertainty and leave that interval unqualified. Inferring the cutoff from when the callers disappear would hide precisely the failure being tested.
4. Both callers enter the same private conversation and independently confirm each other's continuing markers there. Keep both cameras and mics active. Observe the host continuously on both public outputs through the post-transfer interval. End via the normal product action. Obtain each destination's own privately saved replay. Record the downstream event and capture provenance in the private operator receipt. Separate files alone cannot establish separate downstream events.
5. Isolate a continuous window of up to 120 seconds per file with at least one second both before and after transfer. Supply each media timestamp relative to that file's container start (cut followed by observation end). Keep the continuous originals for the approved qualification window.

```sh
python3 -B scripts/private-output-rehearsal/check_captures.py \
  --capture a-live "$A_LIVE_FILE" "$A_LIVE_CUT" "$A_LIVE_END" \
  --capture a-replay "$A_REPLAY_FILE" "$A_REPLAY_CUT" "$A_REPLAY_END" \
  --capture b-live "$B_LIVE_FILE" "$B_LIVE_CUT" "$B_LIVE_END" \
  --capture b-replay "$B_REPLAY_FILE" "$B_REPLAY_CUT" "$B_REPLAY_END"
```

6. Save the scanner's JSON and exit status. Stop both outputs, confirm the host and both callers left, remove the two test broadcasts and saved replays, revoke the temporary ingest keys, delete the local captures/device files/profiles, and verify the downstream resources are gone. Record timestamps, test cost and independent cleanup readbacks. Any pending removal stays open in the operator receipt.

The public host carries blue video and 220 Hz audio. Caller A (Alice) carries green and 660 Hz, and caller B (Bob) carries red and 1000 Hz. The other private room uses cyan and 440 Hz for the guest, and ochre and 1400 Hz for staff. Both receivers must reject either private-room marker throughout the window, plus either caller after transfer. Older captures with a 440 Hz host cannot distinguish that host from the private guest and do not qualify this five-person check. The scanner inspects every decoded video frame scaled to 64×36 and checks each audio channel separately in 100 ms windows with 50 ms overlap. The marker floor is four qualifying pixels or carrier amplitude 0.009 of full scale. Guest and staff colors allow up to 39 units of deviation per RGB channel after decoding. The scanner requires positive markers before transfer and a continuing host afterward, and refuses incomplete observation windows. Quiet signals below those thresholds and content outside the measured interval remain unverified. The offline controls inject each guest or staff signal for half a second, one camera tile or one microphone tone at a time. The checker must name the exact signal on both live captures and both transcoded replays. The offline receivers model downstream recordings from a local mixer. Real provider compositing, transport loss, private event visibility and platform replay require the downstream exercise.

### Private participants

The participant observer runs in the existing signed-in QnAStage browser pages. It imports the exact Daily JS chunk already loaded by the app and samples each remote participant’s playable microphone and camera tracks. It reads the current SDK room and participant sessions. It publishes synthetic solid colours and tones on those already admitted calls. It never creates a room, mints an admission token, starts a stream or records the call.

The isolated host owns the authenticated organizer, four synthetic participants, original caller turns, approved TEST account, room lifetimes and budget. The page origin must be localhost. The API origin, show code and expected Daily domain come from trusted local configuration. Keep bearer URLs, bodies, traces and session IDs out of reports.

Use the existing signed organizer status response to supply the intended participants’ private `id` and `name` fields. `transferFromStage(organizerPage, scope, participants, name)` checks the selected names on the organizer’s board, clicks the normal transfer control, verifies the selected IDs in the native transfer request and returns the destination room ID. To move another on-air caller to an existing room, pass `{ roomID }` in place of the new-room name. Use the private room ID from the organizer’s board. The helper checks that both the transfer request and response identify that exact room. `joinFollowUp(page, scope, roomID, name, staff)` uses the personal invitation or assigned staff queue, clicks Join, and verifies the native admitted response for that exact show, destination and TEST Daily domain. Keep the returned opaque provider room name in memory.

On the two stable sides of a staff switch, call `observeGroups(actors, groups, sdkFile(stats))`. Each actor supplies its Playwright page, one of the four synthetic marker labels, and its own current admitted room. For example, the expected groups before the switch are `[['guest','staff'],['alice','bob']]` and afterward `[['guest'],['alice','bob','staff']]`. Use the staff page’s normal Leave control and wait for departure acknowledgement before opening the next assigned room. The observer requires each expected remote session, rejects additional sessions and playable extra tracks, and checks decoded video and separate audio tones across eight samples. For every pixel of each 96×64 frame, measure color distance as the largest absolute difference on any RGB channel. The expected marker must be within 39 units, and its distance must be at least 42 units smaller than the distance to every other marker. A pixel outside either bound makes the observation inconclusive. Weak mixtures can fall inside both bounds. In an independent Chromium control, a 16×16 tile of the guest marker at 27% opacity over Alice’s marker passed with a maximum deviation of 29 and a minimum margin of 52. Such blends are below the demonstrated detection sensitivity. Each intended audio tone must exceed amplitude 0.035, and each foreign test tone must stay at or below it. The report records the synthetic peer labels and sample count. Per expected peer it also records the maximum distance from the intended color, minimum distance from a foreign color, minimum separation between those distances, minimum intended tone amplitude, and maximum foreign tone amplitude. These are stable-window observations; the two destination outputs, the recorded archive, transitions between observation windows and provider-side cleanup require their own evidence. Release the browser contexts and rooms in the owning rehearsal’s teardown.

Run the isolated adapter controls with Playwright Chromium installed:

    node scripts/private-output-rehearsal/participant-loopback.test.cjs

This command uses local HTTP, Chromium peer connections and synthetic tracks. The eleven controls include two positive cases covering correctly isolated groups and a measured codec shift from synthetic RGB (70,180,70) to (75,212,69). A third, sensitivity-boundary case verifies the 27% tile survives decoding and remains inside both acceptance limits. Eight refusal cases cover an ambiguous midpoint, a color inside the 39-unit bound with insufficient separation, an entire wrong-color track, a remote session from the other room, a duplicate session replacing an expected peer, missing audio, a mixed foreign tone, and a foreign 16×16 video tile on an otherwise correct track. The observer itself never forwards media or synthesizes a receiver’s roster. Real vendor forwarding requires a separately budgeted rehearsal using the real SDK calls in the existing TEST host.
