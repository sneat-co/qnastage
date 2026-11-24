# Private rehearsal destination duration probe

The probe generates a blue host feed with a 440 Hz tone and a visual marker that changes five times a second. A new 128-bit challenge distinguishes each rehearsal. The scanner reports consecutive source ticks and their corresponding capture timestamps. `captureProgressSeconds` caps each distinct tick at the shorter of source and observed playback time. Both commands operate on local MP4 files.

```sh
challenge=$(python3 -c 'import secrets; print(secrets.token_hex(16))')
python3 scripts/destination-duration-probe.py --challenge "$challenge" render /tmp/qnastage-host-test.mp4 --seconds 620
python3 scripts/destination-duration-probe.py --challenge "$challenge" scan /tmp/qnastage-host-test.mp4
```

The generated file is suitable for checking the scanner before rehearsal. At the original 160 × 90 size the marker is a 64 × 64 square beginning at (48, 12). To analyze a composited recording, use `scan <local-capture.mp4> --crop WIDTH HEIGHT LEFT TOP` for its marker. If the marker moves, measure each stable layout independently and keep the original capture timeline. Keep the existing public-output privacy test for audio and caller visibility.

## Provider rehearsal still to be executed

For each private broadcast, retain the original destination assignment and verify the receiving event, channel and bound stream independently. Record the downstream playback with a separate receiver, uninterrupted timing evidence and the advancing marker. Keep the receiver's original capture, the source start time, broadcast IDs and finalization evidence privately. Use an intentionally interrupted destination and a different broadcast as controls. Save the capture and scanner output for both receivers; use each source tick at most once across overlaps. The last tick alone establishes no further duration.

The scanner measures progress of the synthetic source in the supplied file. Event identity, wall-clock delivery, observer continuity and the completeness of a negative result need independent evidence. An edited archive can have continuous playback timestamps across a delivery outage. An absent marker can mean a changed composition or interrupted observation. Such cases leave the billing decision pending. The probe has no connection to the purchase API.
