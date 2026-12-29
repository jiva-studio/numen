#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

# The recording and narration files are inputs. Keep the original takes outside Git.
# public/home: plex-jump, plex-heat, plex-route-lead, plex-route-take, plex-manual-child,
# plex-manual-open and plex-continuous (MP4), plus voice, plex-wide,
# plex-general and plex-create (MP3). public/agent: opening2, voice and closing2 (MP3).
# public/audio/music.mp3 uses the existing music track from the home video.
mkdir -p out
cp public/audio/bgm-source.mp3 public/audio/music.mp3

# The agent take includes a long wait before the second prompt was sent.
ffmpeg -v error -i public/home/plex-continuous.mp4 \
  -vf "setpts='if(lt(T,34.2),PTS,if(lt(T,101.9),34.2/TB+(PTS-34.2/TB)/101.55,PTS-67.033333/TB))',fps=60" \
  -an -c:v h264_videotoolbox -b:v 20M -pix_fmt yuv420p -y public/home/plex-retimed.mp4

# Use the live app title bar from the first recording on the cover.
ffmpeg -v error -ss 47.15 -i public/home/plex-retimed.mp4 -ss 11.2 -i public/home/plex-manual-open.mp4 \
  -filter_complex '[1:v]crop=2560:60:0:0[title];[0:v][title]overlay=0:0[window]' \
  -map '[window]' -frames:v 1 -c:v libwebp -quality 96 -y public/home/plex-window.webp
./node_modules/.bin/remotion still src/index.ts PlexCover out/plex-cover.png "$@"
ffmpeg -v error -i out/plex-cover.png -frames:v 1 -c:v libwebp -quality 91 -y out/plex-cover.webp

./node_modules/.bin/remotion render src/PlexManual.tsx PlexManual out/plex-recording.mp4 \
  --codec=h264 --crf=18 --pixel-format=yuv420p "$@"

# The title bar and graph keep their positions through the change of takes.
# Frame 3808 contains the terminal used to send the second prompt.
ffmpeg -v error -i out/plex-recording.mp4 -filter_complex "
[0:v]split=3[scene][bar][graph];
[bar]trim=start_frame=2688:end_frame=2689,crop=406:34:1302:208,format=yuva420p,
  loop=loop=1910:size=1:start=0,setpts=(N+2689)/(60*TB),fade=t=out:s=1892:n=18:alpha=1[title];
[graph]trim=start_frame=2688:end_frame=2689,setpts=PTS-STARTPTS,crop=692:314:558:502[before];
[scene]select='not(eq(n,3808))',fps=60[clean];
[clean][title]overlay=x=1302:y=208:eof_action=pass:repeatlast=0[v];
[v][before]overlay=x=558:y=502:enable='between(n,2689,2732)'[out]
" -map '[out]' -map 0:a -c:v libx264 -preset fast -crf 16 -pix_fmt yuvj420p -c:a copy \
  -movflags +faststart -y out/numen-plex-research.mp4
