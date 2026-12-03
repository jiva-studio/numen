#!/bin/bash
export PATH=/opt/homebrew/bin:/usr/sbin:/usr/bin:/bin
exec > /tmp/numen-promo/retake_s6.out 2>&1
D=/tmp/numen-demo/demo_driver
BASE=/tmp/numen-promo
STAMP=$(date +%H%M%S)

now_ms() { python3 -c "import time; print(int(time.time()*1000))"; }

nohup caffeinate -u -t 180 >/dev/null 2>&1 </dev/null &
osascript -e "tell application \"System Events\" to set visible of process \"Terminal\" to false"
pkill -f "Openscreen" 2>/dev/null || true

"$BASE/reset_scene.sh" scene1
osascript -e "tell application \"System Events\" to tell process \"numen\"
  set frontmost to true
  set position of window 1 to {95, 118}
  set size of window 1 to {1280, 720}
end tell"
sleep 0.9

# Open Settings BEFORE recording so Scene 6 starts right on Settings + Plugins!
$D move 338 132 0.1
sleep 0.15
$D click 338 132
sleep 0.7
$D move 640 520 0.08
sleep 0.25

S6_OUT="$BASE/m_s6_settings_${STAMP}.mp4"
S6_TSV="$BASE/m_s6_settings_${STAMP}.tsv"
rm -f "$S6_OUT" "$S6_TSV"
export CURSOR_LOG="$S6_TSV"
T_START=$(now_ms)
echo -e "${T_START}\t640\t520\tmove" >> "$S6_TSV"
ffmpeg -y -f avfoundation -framerate 60 -capture_cursor 0 -i "2:none" \
  -vf "crop=2560:1440:190:236" -fps_mode cfr -r 60 -c:v h264_videotoolbox -b:v 16M -pix_fmt yuv420p \
  "$S6_OUT" > "$BASE/ff_m6_set.log" 2>&1 &
FF_PID=$!
sleep 1.1

# Open Command Palette (Cmd+P) RIGHT OVER Settings -> type "Theme" -> Return -> arrow down 6 themes live!
osascript -e "tell application \"System Events\" to keystroke \"p\" using {command down}"
sleep 0.4
$D type "Theme" 18
sleep 0.35
osascript -e "tell application \"System Events\" to key code 36"
sleep 0.45
for i in 1 2 3 4 5 6; do
  osascript -e "tell application \"System Events\" to key code 125"
  sleep 0.55
done
osascript -e "tell application \"System Events\" to key code 53"
sleep 0.45

T_KILL=$(now_ms)
kill -INT $FF_PID; wait $FF_PID 2>/dev/null || true
unset CURSOR_LOG
python3 "$BASE/build_promo.py" plain "$S6_OUT" "$S6_TSV" "$T_KILL"

ffmpeg -y -ss 0.5 -i "$S6_OUT" -frames:v 1 "$BASE/verify_s6_settings_start.png" >/dev/null 2>&1
ffmpeg -y -ss 4.2 -i "$S6_OUT" -frames:v 1 "$BASE/verify_s6_settings_themes.png" >/dev/null 2>&1
echo "S6_PATH=$S6_OUT"
echo "RETAKE_S6_DONE"
