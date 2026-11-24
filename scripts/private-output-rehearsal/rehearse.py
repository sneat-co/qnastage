"""Prepare synthetic Chromium devices or run the two-receiver offline rehearsal."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile

from check_captures import ALL_MARKERS, PROGRAM, PRIVATE_ONLY, LABELS, check, check_set

ROOT = Path(__file__).resolve().parents[2]
DURATION = 6


def ff(*args):
    subprocess.run(["ffmpeg","-v","error","-nostdin","-n",*map(str,args)],check=True)


def devices(out):
    for who, marker in ALL_MARKERS.items():
        color = "0x" + bytes(marker["rgb"]).hex()
        hz = marker["hz"]
        ff("-f","lavfi","-i",f"color={color}:s=160x90:r=15:d={DURATION}",
           "-pix_fmt","yuv420p",out/f"{who}.y4m")
        ff("-f","lavfi","-i",f"sine=frequency={hz}:sample_rate=48000:duration={DURATION}",
           "-c:a","pcm_s16le",out/f"{who}.wav")


def stage_receipt():
    proc = subprocess.run(["go","test","-count=1","-tags=mediarehearsal",
        "-run","^TestPrivateOutputRehearsalGroup$","-v","./facade4qnastage"],
        cwd=ROOT/"backend",env={**os.environ,"GOPROXY":"off","GOWORK":"off"},
        capture_output=True,text=True,check=False)
    if proc.returncode:
        raise RuntimeError(proc.stdout+proc.stderr)
    return json.loads(next(s.removeprefix("REHEARSAL_STAGE ") for s in proc.stdout.splitlines()
                           if s.startswith("REHEARSAL_STAGE ")))


def render(out, stage, name, leak=None):
    # All inputs continue after transfer: dropping an input in the mixer must
    # never appear to pass merely because that caller's camera or mic stopped.
    before, after, cut = stage["before"],stage["after"],stage["cutSeconds"]
    if set(before)!=set(PROGRAM) or after!=["host"]:
        raise ValueError("unexpected stage membership")
    args=["-filter_complex_threads","1"]
    for who in PROGRAM:
        args += ["-i",out/f"{who}.y4m","-i",out/f"{who}.wav"]
    filters=["[0:v]pad=480:90:0:0:black[base]"]
    for n,who in enumerate(("caller-a","caller-b"),1):
        src = "base" if n==1 else "mix1"
        condition=f"lt(t,{cut})"
        if leak==(who,"video"): condition+="+eq(n,75)"  # one private frame
        filters.append(f"[{src}][{2*n}:v]overlay={n*160}:0:enable='{condition}'[mix{n}]")
        aud=f"[{2*n+1}:a]atrim=end={cut}[{who}]"
        if leak==(who,"audio"):
            aud=f"[{2*n+1}:a]volume='if(lt(t,{cut})+between(t,5,5.25),1,0)':eval=frame[{who}]"
        filters.append(aud)
    filters.append("[1:a][caller-a][caller-b]amix=inputs=3:normalize=0:duration=first[sound]")
    ff(*args,"-filter_complex",";".join(filters),"-map","[mix2]","-map","[sound]",
       "-c:v","libx264","-crf","23","-pix_fmt","yuv420p","-c:a","aac","-b:a","128k",
       "-t",DURATION,out/name)
    return out/name


def capture_pair(out,source):
    def receive(label):
        with socket.socket() as listener:
            listener.bind(("127.0.0.1", 0))
            listener.listen(1)
            listener.settimeout(10)
            address=listener.getsockname()
            # Each receiver independently accepts the public program, records
            # its live observation, and produces its own replay transcode.
            def send():
                with socket.create_connection(address,timeout=10) as sock, source.open("rb") as raw:
                    while data:=raw.read(65536):
                        sock.sendall(data)
            with ThreadPoolExecutor(max_workers=1) as sender:
                job=sender.submit(send)
                conn,_=listener.accept()
                with conn,(out/f"{label}-live.mp4").open("xb") as captured:
                    conn.settimeout(10)
                    while data:=conn.recv(65536):
                        captured.write(data)
                job.result()
        ff("-i",out/f"{label}-live.mp4","-c:v","libvpx-vp9","-threads","2","-deadline","realtime",
           "-cpu-used","7","-c:a","libopus",out/f"{label}-replay.webm")
        # The context manager closed each listening socket. A fresh bind with
        # SO_REUSEADDR can be impeded by TIME_WAIT; test acceptability instead.
        with socket.socket() as probe:
            probe.settimeout(.5)
            if probe.connect_ex(address) == 0:
                raise RuntimeError("receiver remains live")
        return {"destination":label,"listenerClosed":True}
    with ThreadPoolExecutor(max_workers=2) as pool:
        return list(pool.map(receive,("a","b")))


def private_room_controls(out, source, cut):
    results = {}
    for who, marker in PRIVATE_ONLY.items():
        for kind in ("audio", "video"):
            case = f"private-{who}-{kind}"
            folder = out / case
            folder.mkdir()
            injected = folder / "injected.mp4"
            if kind == "video":
                color = "0x" + bytes(marker["rgb"]).hex()
                ff("-i", source, "-vf",
                   f"drawbox=x=300:y=20:w=64:h=36:color={color}:t=fill:enable='between(t,4.5,5)'",
                   "-c:v", "libx264", "-c:a", "copy", injected)
            else:
                ff("-i", source, "-f", "lavfi", "-i",
                   f"sine=frequency={marker['hz']}:sample_rate=48000:duration=0.5",
                   "-filter_complex", "[1:a]adelay=4500[t];[0:a][t]amix=normalize=0:duration=first[a]",
                   "-map", "0:v", "-map", "[a]", "-c:v", "copy", "-c:a", "aac", injected)
            capture_pair(folder, injected)
            observations = check_set(capture_inputs(folder, cut))
            failures = {label: obs["failures"] for label, obs in observations.items()}
            if any(found != [f"after: unexpected {who} {kind}"] for found in failures.values()):
                raise RuntimeError((case, failures))
            results[case] = failures
    return results


def capture_inputs(folder, cut):
    return [(label, folder / (label + (".mp4" if label.endswith("live") else ".webm")),
             cut, DURATION) for label in LABELS]


def run(receipt):
    stage=stage_receipt()
    report={"source":"offline model using actual QnAStage group placement","stage":stage}
    with tempfile.TemporaryDirectory(prefix="qnastage-private-output-") as temp:
        out=Path(temp)
        devices(out)
        source=render(out,stage,"public.mp4")
        report["receivers"]=capture_pair(out,source)
        report["captures"]=check_set(capture_inputs(out, stage["cutSeconds"]))
        if any(r["failures"] for r in report["captures"].values()):
            raise RuntimeError(report["captures"])
        report["controls"]=private_room_controls(out, source, stage["cutSeconds"])
        for who in ("caller-a","caller-b"):
            for kind in ("video","audio"):
                case=f"{who}-{kind}"
                bad=render(out,stage,case+".mp4",(who,kind))
                found=check(bad,stage["cutSeconds"],DURATION)["failures"]
                if found!=[f"after: unexpected {who} {kind}"]:
                    raise RuntimeError((case,found))
                report["controls"][case]=found
        # The last 30 ms fall beyond the final hop-aligned window for this cut.
        tail = out / "late-audio.mkv"
        ff("-i", source, "-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=48000:duration=0.03",
           "-filter_complex", "[1:a]volume=4,adelay=5970[late];[0:a][late]amix=normalize=0:duration=first[sum]",
           "-map", "0:v", "-map", "[sum]", "-c:v", "copy", "-c:a", "pcm_s16le", tail)
        late = check(tail, 3.01, DURATION)["failures"]
        if late != ["after: unexpected caller-b audio"]:
            raise RuntimeError(("late audio", late))
        report["controls"]["lateAudio"] = late
        for kind, args in (
            ("video", ["-vf", "trim=end=5.92", "-c:v", "libx264", "-c:a", "copy"]),
            ("audio", ["-af", "atrim=end=5.97", "-c:v", "copy", "-c:a", "pcm_s16le"]),
        ):
            shortened = out / f"short-{kind}.mkv"
            ff("-i", source, *args, shortened)
            missing = check(shortened, stage["cutSeconds"], DURATION)["failures"]
            if f"incomplete {kind} timeline" not in missing:
                raise RuntimeError(("missing tail", kind, missing))
            report["controls"][f"short-{kind}"] = missing
        for kind, args in (
            ("video", ["-vf", "setpts=PTS+0.14/TB", "-fps_mode", "passthrough", "-c:v", "libx264", "-c:a", "copy"]),
            ("audio", ["-af", "asetpts=PTS+0.08/TB", "-c:v", "copy", "-c:a", "pcm_s16le"]),
        ):
            delayed = out / f"late-start-{kind}.mkv"
            ff("-i", source, *args, delayed)
            missing = check(delayed, stage["cutSeconds"], DURATION)["failures"]
            if f"incomplete {kind} timeline" not in missing:
                raise RuntimeError(("missing prefix", kind, missing))
            report["controls"][f"delayed-{kind}"] = missing
        truncated=check(source,stage["cutSeconds"],DURATION+2)["failures"]
        if not {"incomplete audio timeline","incomplete video timeline"}.issubset(truncated):
            raise RuntimeError(("truncation",truncated))
        report["controls"]["truncated"]=truncated
    report["temporaryMediaDeleted"]=not out.exists()
    with receipt.open("x") as f:
        json.dump(report,f,indent=2)
    print(f"Four destination captures passed; all injected marker and timeline controls were detected. Receipt {receipt}")


if __name__=="__main__":
    cli=argparse.ArgumentParser(description=__doc__)
    mode=cli.add_subparsers(dest="mode",required=True)
    mode.add_parser("dry-run").add_argument("receipt",type=Path)
    mode.add_parser("prepare-inputs").add_argument("new_directory",type=Path)
    args=cli.parse_args()
    if args.mode=="dry-run":
        run(args.receipt)
    else:
        args.new_directory.mkdir(mode=0o700)
        devices(args.new_directory)
