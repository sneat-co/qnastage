#!/usr/bin/env python3
"""Offline private rehearsal fixture. Measures synthetic marker progression in local MP4s."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
from fractions import Fraction

RATE = 5
STEP = Fraction(1, RATE)


def marker(challenge, tick):
    sequence = tick.to_bytes(2, "big")
    return sequence + hashlib.sha256(challenge + sequence).digest()[:6]


def render(challenge, seconds, out):
    if not 1 <= seconds <= 3600:
        raise ValueError("choose a duration between 1 and 3600 seconds")
    if out.exists():
        raise ValueError("output already exists")
    args = ["ffmpeg", "-v", "error", "-n", "-f", "rawvideo", "-pixel_format", "gray",
            "-video_size", "8x8", "-framerate", str(RATE), "-i", "pipe:0",
            "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
            "-vf", "scale=64:64:flags=neighbor,format=yuv420p,pad=160:90:48:12:blue",
            "-c:v", "libx264", "-crf", "14", "-c:a", "aac", "-shortest", "-f", "mp4", str(out.resolve())]
    with subprocess.Popen(args, stdin=subprocess.PIPE) as writer:
        for tick in range(seconds * RATE):
            stamp = marker(challenge, tick)
            writer.stdin.write(bytes(255 if b & (1 << n) else 0 for b in stamp for n in range(7, -1, -1)))
        writer.stdin.close()
        if writer.wait():
            raise ValueError("ffmpeg could not render the fixture")


def read_tick(challenge, pixels):
    if len(pixels) != 64 or any(80 <= value <= 175 for value in pixels):
        return None
    value = sum((pixel > 175) << (63 - i) for i, pixel in enumerate(pixels)).to_bytes(8, "big")
    tick = int.from_bytes(value[:2], "big")
    return tick if value == marker(challenge, tick) else None


def scan(challenge, path, crop):
    if not path.is_file():
        raise ValueError("a local MP4 capture is required")
    local = ["-protocol_whitelist", "file,pipe", "-f", "mov", "-i", str(path.resolve())]
    frames = json.loads(subprocess.check_output(["ffprobe", "-v", "error", *local, "-select_streams", "v:0",
                       "-show_frames", "-show_entries", "frame=best_effort_timestamp_time,duration_time", "-of", "json"]))["frames"]
    # Scale the calibrated square once, preserving the underlying frames and their timestamps.
    args = ["ffmpeg", "-v", "error", *local, "-map", "0:v:0", "-an", "-vf",
            f"crop={crop[0]}:{crop[1]}:{crop[2]}:{crop[3]},scale=8:8:flags=area",
            "-fps_mode", "passthrough", "-pix_fmt", "gray", "-f", "rawvideo", "pipe:1"]
    runs = []
    captured_by_tick = {}
    prior = first = last = last_end = None
    with subprocess.Popen(args, stdout=subprocess.PIPE) as decoder:
        for frame in frames:
            stamp = Fraction(frame["best_effort_timestamp_time"])
            duration = Fraction(frame.get("duration_time", 0))
            pixels = decoder.stdout.read(64)
            if len(pixels) != 64:
                raise ValueError("frame count differs between decoder and timestamps")
            tick = read_tick(challenge, pixels)
            if last is not None and stamp <= last:
                raise ValueError("capture has a non-monotonic media timeline")
            # No interpolation through an unobserved frame, discontinuity or freeze.
            contiguous = last_end is not None and 0 < duration <= STEP and abs(stamp - last_end) <= Fraction(1, 1000)
            if not contiguous or tick is None:
                prior = None
            if prior is not None and tick == prior + 1 and abs(stamp - first - STEP) <= Fraction(1, 25):
                # A faster playback clock cannot contribute more time than
                # actually elapsed in the capture. A repeated tick counts once.
                elapsed = min(STEP, stamp - first)
                captured_by_tick[prior] = max(captured_by_tick.get(prior, 0), elapsed)
                if runs and runs[-1]["endTick"] == prior and runs[-1]["endPTS"] == first:
                    runs[-1].update(endTick=tick, endPTS=stamp)
                else:
                    runs.append(dict(startTick=prior, endTick=tick, startPTS=first, endPTS=stamp))
            if prior != tick or not contiguous:
                first = stamp
            prior, last, last_end = tick, stamp, stamp + duration
        if decoder.stdout.read(1) or decoder.wait():
            raise ValueError("incomplete video decode")
    # Report coverage in the original marker sequence. Replaying the same
    # capture or duplicating it as another output must never add duration.
    merged = []
    for start, end in sorted((r["startTick"], r["endTick"]) for r in runs):
        if merged and start <= merged[-1][1]:
            merged[-1][1] = max(end, merged[-1][1])
        else:
            merged.append([start, end])
    return {"markerHz": RATE, "sourceTickRanges": merged,
            "sourceProgressSeconds": sum(end - start for start, end in merged) / RATE,
            "captureProgressSeconds": float(sum(captured_by_tick.values())),
            "captureRuns": [{**r, "startPTS": str(r["startPTS"]), "endPTS": str(r["endPTS"])} for r in runs]}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--challenge", required=True, help="fresh 128-bit rehearsal identifier in hex")
    actions = parser.add_subparsers(dest="action", required=True)
    make = actions.add_parser("render")
    make.add_argument("output", type=Path)
    make.add_argument("--seconds", type=int, default=620)
    verify = actions.add_parser("scan")
    verify.add_argument("capture", type=Path)
    verify.add_argument("--crop", nargs=4, type=int, default=(64, 64, 48, 12), metavar=("WIDTH", "HEIGHT", "LEFT", "TOP"))
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9a-f]{32}", args.challenge):
        parser.error("challenge must be 32 lowercase hexadecimal digits")
    challenge = bytes.fromhex(args.challenge)
    if args.action == "render":
        render(challenge, args.seconds, args.output)
    else:
        if min(args.crop[:2]) < 8 or min(args.crop[2:]) < 0:
            parser.error("invalid marker crop")
        print(json.dumps(scan(challenge, args.capture, args.crop), indent=2))


if __name__ == "__main__":
    main()
