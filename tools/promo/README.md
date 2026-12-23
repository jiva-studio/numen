# Numen Promo Video Toolkit

Reproducible macOS pipeline for recording 2560×1440 @ 60 FPS Retina promo scenes of `Numen.app` with Apple Vision OCR targeting, synced vector cursor telemetry (`.mp4.cursor.json`), CoreGraphics title cards, ElevenLabs v4 voiceover, and a script that assembles an editable **Openscreen** project.

## Layout

- `driver/demo_driver.swift` — CoreGraphics + Apple Vision OCR automation driver with cursor telemetry logging (`CURSOR_LOG`).
- `cards/make_card.swift` — 2560×1440 title-card renderer in Numen's palette (`#F4F1E8`, `#2B2622`, `#9A5220`).
- `scripts/reset_scene.sh` — resets the isolated Physics seed vault and injects the exact pane layout into `index.db`.
- `scripts/build_promo.py` — piecewise `ffmpeg` speed-ramping with cursor timestamp remapping and Openscreen v9 project assembly.
- `scripts/record_scenes_1_to_4.command`, `record_scene_5.command`, `record_scene_6.command` — macOS `Terminal.app` capture scripts.
- `scripts/generate_audio.py` — ElevenLabs `eleven_v4` voiceover generator (reads `ELEVENLABS_API_KEY` from env) + Mixkit BGM processor.
- `config/numen.json` — clean promo settings (`md.numen.tools.taxonomy` enabled; title-bar status plugins disabled).
- `vault/` — deterministic `Physics` seed vault (18 linked markdown notes + 47s `Lectures/Lecture 4.mp3`).
- `pro/` — Remotion project of the videos on the website: `NumenProPromo` for the Numen Pro page, `NumenPromo` and its cover `HomeCover` for the home page (`src/home/`).

## Recordings

Recordings and screenshots of the app are not in the repository. Before a render of `pro/`, take them again:

- `pro/public/screens/agent/`: run `pro/shoot.mjs`.
- `pro/public/home/*.mp4`: record the scenes on macOS as described below; `pro/shootLecture.mjs` puts the long lecture into its scene.
- `pro/public/phone/screen.mp4`, for `PhoneTour`, the upright video of the phone, and `screen-wide.mp4`, for `PhoneTourWide`, the 16:9 video for Google Play: see below.
- The other pictures of `pro/public/screens/` and `pro/public/home/window.webp` are screenshots of the app, named in the scenes that show them.

The voice and the music are stored in [Git LFS](https://git-lfs.com). Without `git-lfs`, a checkout has small text pointers in their place:

```bash
git lfs install --skip-repo
git lfs pull --include "tools/promo/**"
```

## Make the video of the phone

With the Storybook of the phone (`apps/mobile/notes/ui`) running, film its story, write the sounds and render:

```bash
cd tools/promo/pro
PHONE=http://127.0.0.1:6232 OUT=/tmp/tour node shootPhone.mjs
ffmpeg -framerate 60 -i /tmp/tour/%05d.jpg -vf format=yuv420p -c:v libx264 -crf 13 -g 12 public/phone/screen.mp4
python3 ../scripts/make_phone_sounds.py
npx remotion render src/index.ts PhoneTour out/phone.mp4 --codec=h264 --crf=17 --pixel-format=yuv420p
```

The wide video shows the whole phone in a frame, so film the story on a taller screen, the shape of a real phone. The last command brings the sound to the loudness of YouTube:

```bash
PHONE=http://127.0.0.1:6232 OUT=/tmp/tour-wide HEIGHT=892 node shootPhone.mjs
ffmpeg -framerate 60 -i /tmp/tour-wide/%05d.jpg -vf format=yuv420p -c:v libx264 -crf 13 -g 12 public/phone/screen-wide.mp4
npx remotion render src/index.ts PhoneTourWide out/phone-wide.mp4 --codec=h264 --crf=17 --pixel-format=yuv420p
ffmpeg -i out/phone-wide.mp4 -c:v copy -af loudnorm=I=-16:TP=-1.5 -ar 48000 -c:a aac -b:a 192k -movflags +faststart out/phone-wide-loud.mp4
```

## Regenerate voiceover & music

```bash
ELEVENLABS_API_KEY=... python3 tools/promo/scripts/generate_audio.py
```

## Re-record scenes on macOS

1. Grant Accessibility permission to `Terminal.app` and Screen Recording permission to `ffmpeg` / `Terminal.app`.
2. Compile the Swift helpers:
   ```bash
   swiftc -O tools/promo/driver/demo_driver.swift -o /tmp/numen-demo/demo_driver
   swiftc -O tools/promo/cards/make_card.swift -o /tmp/numen-promo/make_card
   ```
3. Copy `vault/` to `/tmp/numen-promo/template/Physics`, and `config/numen.json`, `scripts/reset_scene.sh` and `scripts/build_promo.py` to `/tmp/numen-promo/`. Put the title cards into `/tmp/numen-promo/cards/`.
4. Run a `.command` script in `Terminal.app`. `NUMEN_BIN` names the application to record; the default is `/Applications/Numen.app/Contents/MacOS/numen`. The Openscreen project is written to `/tmp/numen-promo/promo.openscreen`:
   ```bash
   NUMEN_BIN=/path/to/Numen.app/Contents/MacOS/numen tools/promo/scripts/record_scenes_1_to_4.command
   ```
