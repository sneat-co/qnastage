# Check two private broadcast outputs

This rehearsal follows a host and two consented synthetic callers from an on-air show into a shared private follow-up for the callers. The host remains on air. Each caller keeps their own camera and microphone running through the transfer.

## Executed offline

From the repository root, use Python 3.11+, FFmpeg/FFprobe with H.264, AAC, VP9 and Opus, Go with the repository dependencies available locally, and Chrome with the repository's Playwright dependency. Use a fresh path for every receipt and input folder.

```sh
python3 -B scripts/private-output-rehearsal/rehearse.py dry-run /private/tmp/askstage-two-output.json
python3 -B scripts/private-output-rehearsal/rehearse.py prepare-inputs /private/tmp/askstage-test-cameras
node scripts/private-output-rehearsal/check_devices.cjs /private/tmp/askstage-test-cameras
```

The tagged Go test reads the organizer board, selects both on-air handles, submits one group transfer at second 3 of the fixture clock, and verifies that both invitations refer to the same room. The local mixer uses that before/after membership. Two receivers on independent loopback sockets capture its output and separately transcode their own replay. The receipt includes both listener closures, SHA-256 values, detection counts, negative controls and temporary media deletion. The Chromium check opens a browser process per participant and measures its actual camera pixels and microphone spectrum before and after second 3. Both commands close their own browsers and listeners. Remove the six generated device files and their directory after inspection.

## Planned downstream acceptance (unexecuted)

1. Use two separately authorized **private** destination events with private replay enabled. Check both downstream identities, visibility and recording settings first. Launch a fresh browser process/profile per participant with the matching fake camera and microphone files. The browser check above contains the exact Chromium flags. Use an organizer and two test callers in their normal signed-in AskStage flows. Keep private URLs, tokens, destination keys and profiles out of receipts.
2. In the organizer dashboard, select the two destinations and start the show. Have both callers consent and join the stage. Use independent viewers of the respective downstream broadcasts to capture audio and video locally. Verify all three markers on each destination before starting the timed transfer.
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

The host carries blue video and 440 Hz audio. Caller A carries green and 660 Hz, caller B red and 1000 Hz. The scanner inspects every decoded video frame scaled to 64×36 and checks each audio channel separately in 100 ms windows with 50 ms overlap. The marker floor is four qualifying pixels or carrier amplitude 0.009 of full scale. The scanner requires positive markers before transfer and a continuing host afterward, and refuses incomplete observation windows. Quiet signals below those thresholds and content outside the measured interval remain unverified. The offline receivers model downstream recordings from a local mixer. Real provider compositing, transport loss, private event visibility and platform replay require the downstream exercise.
