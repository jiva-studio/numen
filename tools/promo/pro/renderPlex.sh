#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

# The complete app take and its pointer track share one time base.
# public/home: plex-continuous.mp4, voice, plex-wide, plex-general and plex-create (MP3).
# public/agent: opening2, voice and closing2 (MP3).
mkdir -p out
cp public/audio/bgm-source.mp3 public/audio/music.mp3

coverTime=$(node -p "require('./src/home/plex-retimed-timing.json').coverTime / 1000")
ffmpeg -v error -ss "$coverTime" -i public/home/plex-continuous.mp4 \
  -frames:v 1 -c:v libwebp -quality 96 -y public/home/plex-window.webp
./node_modules/.bin/remotion still src/index.ts PlexCover out/plex-cover.png "$@"
ffmpeg -v error -i out/plex-cover.png -frames:v 1 -c:v libwebp -quality 91 -y out/plex-cover.webp

./node_modules/.bin/remotion render src/PlexManual.tsx PlexManual out/numen-plex-research.mp4 \
  --codec=h264 --crf=18 --pixel-format=yuv420p "$@"
