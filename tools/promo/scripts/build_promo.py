import datetime, json, pathlib, subprocess, sys, uuid

RECORDINGS = pathlib.Path.home() / "Library/Application Support/openscreen/recordings"

def find_reference_cursor() -> pathlib.Path:
    """Returns the cursor file of the newest Openscreen recording; its cursor pictures are reused."""
    found = sorted(RECORDINGS.glob("*.mp4.cursor.json"), key=lambda path: path.stat().st_mtime)
    if not found:
        raise SystemExit(f"Record anything in Openscreen once: no cursor file in {RECORDINGS}")
    return found[-1]

def probe_video(mp4: pathlib.Path):
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-select_streams", "v:0",
        "-show_entries", "stream=width,height,duration", "-of", "json", str(mp4)
    ]).decode()
    s = json.loads(out)["streams"][0]
    return int(s["width"]), int(s["height"]), float(s["duration"])

def write_cursor_json(mp4: pathlib.Path, tsv: pathlib.Path, t_frame0: int, dur_ms: int, remap_fn=None):
    ref_data = json.loads(find_reference_cursor().read_text())
    default_asset_id = ref_data["assets"][0]["id"]
    samples = []
    prev = None
    for line in tsv.read_text().splitlines():
        if not line.strip():
            continue
        ts, x, y, kind = line.split("\t")
        raw_tms = max(0, int(ts) - t_frame0)
        tms = int(round(remap_fn(raw_tms))) if remap_fn else raw_tms
        if tms < 0 or tms > dur_ms:
            continue
        cx = round(max(0.0, min(1.0, (float(x) - 95.0) / 1280.0)), 6)
        cy = round(max(0.0, min(1.0, (float(y) - 118.0) / 720.0)), 6)
        if prev is not None and tms - prev["timeMs"] > 40:
            t_hold = prev["timeMs"] + 33
            while t_hold < tms - 10:
                samples.append({"timeMs": t_hold, "cx": prev["cx"], "cy": prev["cy"], "visible": True, "interactionType": "move", "assetId": default_asset_id})
                t_hold += 33
            samples.append({"timeMs": tms - 1, "cx": prev["cx"], "cy": prev["cy"], "visible": True, "interactionType": "move", "assetId": default_asset_id})
        s = {"timeMs": tms, "cx": cx, "cy": cy, "visible": True, "interactionType": kind, "assetId": default_asset_id}
        samples.append(s)
        prev = s
    if prev is not None:
        t_hold = prev["timeMs"] + 33
        while t_hold <= dur_ms:
            samples.append({"timeMs": t_hold, "cx": prev["cx"], "cy": prev["cy"], "visible": True, "interactionType": "move", "assetId": default_asset_id})
            t_hold += 33

    # Show cursor only from first movement/click until 400ms after the last one (never blink mid-scene)
    if samples:
        first_active = None
        last_active = None
        prev_cx, prev_cy = samples[0]["cx"], samples[0]["cy"]
        for idx, s in enumerate(samples):
            moved = idx > 0 and ((s["cx"] - prev_cx) ** 2 + (s["cy"] - prev_cy) ** 2) ** 0.5 > 0.002
            clicked = s["interactionType"] in ("click", "mouseup")
            if moved or clicked:
                if first_active is None:
                    first_active = s["timeMs"]
                last_active = s["timeMs"]
            prev_cx, prev_cy = s["cx"], s["cy"]
        for s in samples:
            s["visible"] = (
                first_active is not None
                and first_active <= s["timeMs"] <= last_active + 400
            )

    out = pathlib.Path(str(mp4) + ".cursor.json")
    out.write_text(json.dumps({"version": 2, "provider": "native", "samples": samples, "assets": ref_data["assets"]}))
    return len(samples)

def speed_ramp_clip(in_mp4: pathlib.Path, out_mp4: pathlib.Path, tsv: pathlib.Path, t_kill: int, ramp_start_ms: int, ramp_end_ms: int, factor: float):
    w, h, raw_dur = probe_video(in_mp4)
    raw_dur_ms = int(round(raw_dur * 1000))
    t_frame0 = t_kill - raw_dur_ms

    s1 = max(0.05, min(raw_dur - 0.2, ramp_start_ms / 1000.0))
    s2 = max(s1 + 0.1, min(raw_dur - 0.1, ramp_end_ms / 1000.0))

    fc = (
        f"[0:v]trim=0:{s1:.3f},setpts=PTS-STARTPTS[v0];"
        f"[0:v]trim={s1:.3f}:{s2:.3f},setpts=(PTS-STARTPTS)/{factor:.4f}[v1];"
        f"[0:v]trim={s2:.3f},setpts=PTS-STARTPTS[v2];"
        f"[v0][v1][v2]concat=n=3:v=1:a=0[v]"
    )
    subprocess.check_call([
        "ffmpeg", "-y", "-i", str(in_mp4),
        "-filter_complex", fc, "-map", "[v]",
        "-fps_mode", "cfr", "-r", "60",
        "-c:v", "h264_videotoolbox", "-b:v", "16M", "-pix_fmt", "yuv420p",
        str(out_mp4)
    ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

    _, _, new_dur = probe_video(out_mp4)
    new_dur_ms = int(round(new_dur * 1000))
    s1_ms, s2_ms = s1 * 1000.0, s2 * 1000.0

    def remap(tms: float) -> float:
        if tms <= s1_ms:
            return tms
        if tms <= s2_ms:
            return s1_ms + (tms - s1_ms) / factor
        return s1_ms + (s2_ms - s1_ms) / factor + (tms - s2_ms)

    n = write_cursor_json(out_mp4, tsv, t_frame0, new_dur_ms, remap)
    print(f"RAMPED: {out_mp4.name} ({raw_dur:.2f}s -> {new_dur:.2f}s, {n} cursor samples)")

def plain_clip(mp4: pathlib.Path, tsv: pathlib.Path, t_kill: int):
    _, _, dur = probe_video(mp4)
    dur_ms = int(round(dur * 1000))
    t_frame0 = t_kill - dur_ms
    n = write_cursor_json(mp4, tsv, t_frame0, dur_ms)
    print(f"PLAIN: {mp4.name} ({dur:.2f}s, {n} cursor samples)")

def assemble_project(title: str, out_proj: pathlib.Path, clip_specs):
    now_iso = datetime.datetime.now(datetime.timezone.utc).isoformat().replace("+00:00", "Z")
    proj_id = f"proj_{uuid.uuid4()}"
    assets = []
    clips = []
    t_cursor = 0.0
    for label, mp4_str in clip_specs:
        mp4 = pathlib.Path(mp4_str)
        w, h, dur = probe_video(mp4)
        asset_id = f"asset_{uuid.uuid4()}"
        clip_id = f"clip_{uuid.uuid4()}"
        assets.append({
            "id": asset_id,
            "kind": "video",
            "label": mp4.name,
            "originalPath": str(mp4),
            "durationSec": round(dur, 6),
            "sizeBytes": mp4.stat().st_size,
            "video": {"codec": "h264", "width": w, "height": h, "fps": 60},
            "cameraTrack": None
        })
        clips.append({
            "id": clip_id,
            "assetId": asset_id,
            "sourceStartSec": 0,
            "sourceEndSec": round(dur, 6),
            "timelineStartSec": round(t_cursor, 6),
            "timelineEndSec": round(t_cursor + dur, 6),
            "wordRefs": [],
            "origin": "user",
            "reason": label
        })
        t_cursor += dur

    project = {
        "schemaVersion": 9,
        "project": {
            "id": proj_id,
            "title": title,
            "createdAt": now_iso,
            "updatedAt": now_iso,
            "primaryAssetId": assets[0]["id"]
        },
        "assets": assets,
        "transcript": None,
        "transcripts": [],
        "timeline": {
            "clips": clips,
            "gaps": [],
            "trimRanges": [],
            "muteRanges": [],
            "speedRanges": [],
            "captionRanges": []
        },
        "annotations": [],
        "zoomRanges": [],
        "shaderEffectRanges": [],
        "audioTracks": [],
        "legacyEditor": {
            "wallpaper": "/wallpapers/wallpaper18.jpg",
            "wallpaperMotion": "drift",
            "backgroundBlur": 0,
            "aspectRatio": "auto",
            "formatFollowCursor": True,
            "frame": "none",
            "shadowIntensity": 0.6,
            "padding": 25,
            "borderRadius": 18
        }
    }
    out_proj.write_text(json.dumps(project, indent=2))
    print(f"ASSEMBLED: {out_proj} ({len(clips)} clips, total {t_cursor:.2f}s)")

if __name__ == "__main__":
    cmd = sys.argv[1]
    if cmd == "ramp":
        speed_ramp_clip(
            pathlib.Path(sys.argv[2]), pathlib.Path(sys.argv[3]),
            pathlib.Path(sys.argv[4]), int(sys.argv[5]),
            int(sys.argv[6]), int(sys.argv[7]), float(sys.argv[8])
        )
    elif cmd == "plain":
        plain_clip(pathlib.Path(sys.argv[2]), pathlib.Path(sys.argv[3]), int(sys.argv[4]))
    elif cmd == "assemble":
        title = sys.argv[2]
        out_proj = pathlib.Path(sys.argv[3])
        specs = []
        args = sys.argv[4:]
        for i in range(0, len(args), 2):
            specs.append((args[i], args[i+1]))
        assemble_project(title, out_proj, specs)
