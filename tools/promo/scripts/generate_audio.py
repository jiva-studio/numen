#!/usr/bin/env python3
"""Generates ElevenLabs v4 voiceover tracks with continuity and mixes them with background music.

Requires ELEVENLABS_API_KEY in the environment and ffmpeg/ffprobe in PATH.
"""
import json
import os
import pathlib
import subprocess
import time
import urllib.request

PROJ_DIR = pathlib.Path(__file__).resolve().parent.parent / "project"
ASSETS_DIR = PROJ_DIR / "assets"
VOICE_ID = os.environ.get("ELEVENLABS_VOICE_ID", "SkTrsOLN0P3ZmVSoI2k7")  # Halit - Warm, Natural tone
BGM_URL = os.environ.get("PROMO_BGM_URL", "https://assets.mixkit.co/music/1167/1167.mp3")
KEY = os.environ.get("ELEVENLABS_API_KEY")


def probe_audio(mp3: pathlib.Path) -> float:
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-select_streams", "a:0",
        "-show_entries", "stream=duration", "-of", "json", str(mp3),
    ]).decode()
    return float(json.loads(out)["streams"][0]["duration"])


def main() -> None:
    if not KEY:
        raise SystemExit("Set ELEVENLABS_API_KEY before running generate_audio.py")

    stamp = time.strftime("%H%M%S")
    proj_path = PROJ_DIR / "numen_promo_full.openscreen"
    proj = json.loads(proj_path.read_text())
    clips = proj["timeline"]["clips"]
    starts = {c["reason"]: c["timelineStartSec"] for c in clips}
    total_dur = clips[-1]["timelineEndSec"]

    vo_lines = [
        ("vo1", starts["Title 1 - Write your notes"] + 0.30,    "Start with a note. Connect ideas as you write, and keep everything right on your machine."),
        ("vo2", starts["Title 2 - Navigate by meaning"] + 0.35, "See how your thoughts connect. Move through ideas visually, and watch your notes follow."),
        ("vo3", starts["Title 3 - Ask your vault"] + 0.35,      "Ask your vault a question. Your AI reads what you have actually written, and shows you what is missing."),
        ("vo4", starts["Title 4 - Control your vault"] + 0.35,  "Or go further... give it a single idea, and watch it build the structure for you, in real time."),
        ("vo5", starts["Title 5 - Listen & transcribe"] + 0.25, "Drop in any lecture, and get a clean transcript in seconds, completely offline."),
        ("vo6", starts["Title 6 - Make it yours"] + 1.05,       "Extend it with plugins. Shape how it looks and feels, so it works the way you think."),
        ("vo7", starts["Outro - Numen"] + 0.20,                 "Numen. Turn information into knowledge."),
    ]

    tmp_dir = pathlib.Path("/tmp/numen-promo-audio")
    tmp_dir.mkdir(parents=True, exist_ok=True)

    vo_specs = []
    prev_end = 0.0
    for idx, (name, start_sec, text) in enumerate(vo_lines):
        raw_p = tmp_dir / f"{name}_{stamp}_raw.mp3"
        fin_p = tmp_dir / f"{name}_{stamp}.mp3"
        body = {
            "text": text,
            "model_id": "eleven_v4",
            "voice_settings": {
                "stability": 0.32,
                "similarity_boost": 0.78,
                "style": 0.55,
                "use_speaker_boost": True,
            },
        }
        if idx > 0:
            body["previous_text"] = vo_lines[idx - 1][2]
        if idx < len(vo_lines) - 1:
            body["next_text"] = vo_lines[idx + 1][2]

        req = urllib.request.Request(
            f"https://api.elevenlabs.io/v1/text-to-speech/{VOICE_ID}?output_format=mp3_44100_128",
            data=json.dumps(body).encode(),
            headers={"xi-api-key": KEY, "Content-Type": "application/json", "Accept": "audio/mpeg"},
            method="POST",
        )
        with urllib.request.urlopen(req, timeout=30) as resp:
            raw_p.write_bytes(resp.read())

        subprocess.check_call([
            "ffmpeg", "-y", "-i", str(raw_p),
            "-af", "highpass=f=75,equalizer=f=180:t=q:w=1.2:g=1.8,equalizer=f=6500:t=q:w=2.0:g=-1.8",
            "-c:a", "libmp3lame", "-b:a", "192k", str(fin_p),
        ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        raw_p.unlink(missing_ok=True)

        dur = probe_audio(fin_p)
        if prev_end > 0 and start_sec < prev_end + 1.15:
            start_sec = round(prev_end + 1.15, 2)
        vo_specs.append((fin_p, start_sec))
        prev_end = start_sec + dur
        print(f"OK {name} @ {start_sec:.2f}s (len={dur:.2f}s)")

    vo_master = ASSETS_DIR / f"numen_vo_v4_{stamp}.mp3"
    inputs = ["-f", "lavfi", "-t", f"{total_dur:.3f}", "-i", "anullsrc=r=44100:cl=stereo"]
    filters = []
    mix_labels = ["[0:a]"]
    for idx, (p, st) in enumerate(vo_specs, start=1):
        inputs += ["-i", str(p)]
        delay_ms = int(round(st * 1000))
        filters.append(f"[{idx}:a]aformat=sample_rates=44100:channel_layouts=stereo,adelay={delay_ms}|{delay_ms}[a{idx}]")
        mix_labels.append(f"[a{idx}]")
    joined = "".join(mix_labels)
    fc = ";".join(filters) + f";{joined}amix=inputs={len(mix_labels)}:duration=first:normalize=0,loudnorm=I=-16:TP=-1.5:LRA=11[out]"
    subprocess.check_call([
        "ffmpeg", "-y", *inputs, "-filter_complex", fc, "-map", "[out]",
        "-c:a", "libmp3lame", "-b:a", "192k", str(vo_master),
    ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

    bgm_raw = tmp_dir / f"bgm_raw_{stamp}.mp3"
    bgm_final = ASSETS_DIR / f"numen_bgm_{stamp}.mp3"
    req_dl = urllib.request.Request(BGM_URL, headers={"User-Agent": "Mozilla/5.0"})
    with urllib.request.urlopen(req_dl, timeout=30) as r:
        bgm_raw.write_bytes(r.read())
    fade_out_st = max(0.0, total_dur - 2.6)
    subprocess.check_call([
        "ffmpeg", "-y", "-stream_loop", "-1", "-i", str(bgm_raw), "-t", f"{total_dur:.3f}",
        "-af", f"afade=t=in:st=0:d=0.8,afade=t=out:st={fade_out_st:.3f}:d=2.6,loudnorm=I=-18:TP=-2:LRA=11",
        "-c:a", "libmp3lame", "-b:a", "192k", str(bgm_final),
    ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    bgm_raw.unlink(missing_ok=True)
    print(f"Generated:\n  VO:  {vo_master}\n  BGM: {bgm_final}")


if __name__ == "__main__":
    main()
