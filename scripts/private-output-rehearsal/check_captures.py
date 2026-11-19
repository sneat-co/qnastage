"""Check two timestamp-aligned destination captures and their replays, locally."""
import argparse
from array import array
import collections
import hashlib
import json
import math
from pathlib import Path
import subprocess

PALETTE = json.loads(Path(__file__).with_name("markers.json").read_text())
ROOM = PALETTE["private"]
PROGRAM = {"host": PALETTE["host"], "caller-a": ROOM["alice"], "caller-b": ROOM["bob"]}
PRIVATE_ONLY = {"guest": ROOM["guest"], "staff": ROOM["staff"]}
ALL_MARKERS = {**PROGRAM, **PRIVATE_ONLY}
LABELS = ("a-live", "a-replay", "b-live", "b-replay")
RATE = 8000
BLOCK = 800  # Sliding 100-ms tone window, 50-ms hop.
def tone_kernel(hz):
    return [complex(math.cos(2*math.pi*hz*n/RATE), math.sin(2*math.pi*hz*n/RATE))
            for n in range(BLOCK)]


KERNEL = {who: tone_kernel(marker["hz"]) for who, marker in ALL_MARKERS.items()}


def probe(path, *args):
    return json.loads(subprocess.check_output(["ffprobe", "-v", "error", "-protocol_whitelist",
        "file,pipe", *args, "-of", "json", str(path)]))


def decode(path, seconds, args):
    return subprocess.check_output(["ffmpeg", "-nostdin", "-v", "error", "-protocol_whitelist",
        "file,pipe", "-i", str(path), "-t", str(seconds), *args, "pipe:1"])


def check(path, cut, end):
    if not path.is_file() or not 1 <= cut <= end - 1 or end > 120:
        raise ValueError("use a local file and a 2–120 second window with at least a second on each side")
    streams = probe(path, "-show_streams")["streams"]
    video, audio = [[s for s in streams if s["codec_type"] == kind] for kind in ("video", "audio")]
    if len(video) != 1 or len(audio) != 1 or not 1 <= audio[0]["channels"] <= 8:
        raise ValueError("expected one video stream and one audio stream with 1–8 channels")
    # Cut and end are relative to the capture's container start, rather than
    # separately removing each track's offset. Keep every decoded video frame.
    start = float(probe(path, "-show_format")["format"].get("start_time", 0))
    stamps = probe(path, "-select_streams", "v:0", "-read_intervals", f"%+{end+2}",
                   "-show_frames", "-show_entries", "frame=best_effort_timestamp_time,duration_time")["frames"]
    times = [float(f["best_effort_timestamp_time"])-start for f in stamps]
    pixels = decode(path, end, ["-map","0:v:0","-vf","scale=64:36:flags=area","-fps_mode",
                                "passthrough","-pix_fmt","rgb24","-f","rawvideo"])
    fs = 64*36*3
    nframes = len(pixels)//fs
    if not nframes or nframes > len(times) or len(pixels)%fs:
        raise ValueError("incomplete frame timestamps")
    times = times[:nframes]
    counts = {phase: {who: collections.Counter() for who in ALL_MARKERS} for phase in ("before","after")}
    totals = {phase: collections.Counter() for phase in counts}
    faults = set()
    durations = [float(frame.get("duration_time", 0)) for frame in stamps[:nframes]]
    # One millisecond accommodates timestamp rounding in a Matroska timebase.
    # Each frame must cover its displayed interval, even for variable frame rates.
    if (times[0] > .0011 or times[-1] + durations[-1] < end - .0011
        or any(d <= 0 for d in durations)
        or any(b <= a or b > a + d + .0011 for a, b, d in zip(times, times[1:], durations))):
        faults.add("incomplete video timeline")
    for i, time in enumerate(times):
        phase = "before" if time < cut else "after"
        totals[phase]["video"] += 1
        frame = pixels[i*fs:(i+1)*fs]
        hits = collections.Counter()
        for r,g,b in zip(frame[0::3], frame[1::3], frame[2::3]):
            # Cyan guest and ochre staff come from the existing private room.
            # Allow the measured codec shift of up to 39 per RGB component.
            for who, marker in PRIVATE_ONLY.items():
                cr, cg, cb = marker["rgb"]
                if max(abs(r-cr), abs(g-cg), abs(b-cb)) <= 39:
                    hits[who] += 1
            if b > 100 and b > 1.5 * max(r,g):
                hits["host"] += 1
            if g > 85 and g > 1.5 * max(r,b):
                hits["caller-a"] += 1
            if r > 100 and r > 1.5 * max(g,b):
                hits["caller-b"] += 1
        for who in ALL_MARKERS:
            counts[phase][who]["video"] += hits[who] >= 4
    channels = audio[0]["channels"]
    pcm = array("h", decode(path, end, ["-map","0:a:0","-ar",str(RATE),"-f","s16le"]))
    offset = float(audio[0].get("start_time",start))-start
    if offset > .0011 or offset + len(pcm)/(channels*RATE) < end - .0011:
        faults.add("incomplete audio timeline")
    audio_frames = probe(
        path, "-select_streams", "a:0", "-read_intervals", f"%+{end+2}",
        "-show_frames", "-show_entries", "frame=best_effort_timestamp_time,nb_samples"
    )["frames"]
    expected = offset
    for frame in audio_frames:
        position = float(frame["best_effort_timestamp_time"]) - start
        if abs(position - expected) > .0011:
            faults.add("incomplete audio timeline")
        expected = position + int(frame["nb_samples"]) / int(audio[0]["sample_rate"])
        if expected >= end:
            break
    if expected < end - .0011:
        faults.add("incomplete audio timeline")
    # Never downmix stereo: opposing channel phases can cancel a real leak.
    samples = [pcm[i::channels] for i in range(channels)]
    for phase, lo, hi in (("before",0,cut),("after",cut,end)):
        first=max(0,round((lo-offset)*RATE))
        last=min(len(samples[0]),round((hi-offset)*RATE))
        stop = last - BLOCK
        starts = list(range(first, stop + 1, BLOCK // 2))
        if starts and starts[-1] != stop:
            starts.append(stop)
        for idx in starts:
            totals[phase]["audio"] += 1
            for who, kernel in KERNEL.items():
                peak = max(2*abs(sum(s*z for s,z in zip(ch[idx:idx+BLOCK],kernel)))/(32768*BLOCK) for ch in samples)
                counts[phase][who]["audio"] += peak >= .009
    for phase in counts:
        for kind in ("video","audio"):
            if not totals[phase][kind]:
                faults.add("incomplete "+kind+" timeline")
            for who in ALL_MARKERS:
                present = counts[phase][who][kind]
                if who == "host" or (phase == "before" and who in PROGRAM):
                    if present < max(1, totals[phase][kind]*.80):
                        faults.add(f"{phase}: missing {who} {kind}")
                elif present:
                    faults.add(f"{phase}: unexpected {who} {kind}")
    with path.open("rb") as raw:
        digest = hashlib.file_digest(raw,"sha256").hexdigest()
    return {"markerProfile":"public-host-and-two-private-groups","sha256":digest,"cutSeconds":cut,"endSeconds":end,"totals":totals,
            "hits":counts,"videoInterval":[times[0],times[-1]+durations[-1]],
            "audioInterval":[offset,expected],"timestampToleranceSeconds":.0011,"failures":sorted(faults)}


def check_set(items):
    if {r[0] for r in items} != set(LABELS) or len(items)!=4:
        raise ValueError("supply exactly a-live, a-replay, b-live and b-replay")
    identities = [(Path(r[1]).stat().st_dev,Path(r[1]).stat().st_ino) for r in items]
    if len(set(identities))!=4:
        raise ValueError("each observation needs its own capture file")
    return {label:check(Path(path),float(cut),float(end)) for label,path,cut,end in items}


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--capture",nargs=4,action="append",required=True,metavar=("LABEL","FILE","CUT_SECONDS","END_SECONDS"))
    result = check_set(cli.parse_args().capture)
    print(json.dumps(result,indent=2))
    raise SystemExit(any(r["failures"] for r in result.values()))
