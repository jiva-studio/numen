#!/bin/bash
export PATH=/opt/homebrew/bin:/usr/sbin:/usr/bin:/bin
exec > /tmp/numen-promo/retake_s5.out 2>&1
D=/tmp/numen-demo/demo_driver
BASE=/tmp/numen-promo
STAMP=$(date +%H%M%S)
CARDS_TS=151610
VAULT_ID="01JPHYSICS0000000000000001"
NUMEN="/Users/akdasa/Projects/jiva-studio/numen/worktrees/promo-build/Numen.app/Contents/MacOS/numen"

now_ms() { python3 -c "import time; print(int(time.time()*1000))"; }

nohup caffeinate -u -t 180 >/dev/null 2>&1 </dev/null &
osascript -e "tell application \"System Events\" to set visible of process \"Terminal\" to false"
pkill -f "Openscreen" 2>/dev/null || true
pkill -f "$NUMEN" 2>/dev/null || true
sleep 0.8

rm -rf "$BASE/vault"
cp -R "$BASE/template/Physics" "$BASE/vault"

VAULT_ID="$VAULT_ID" DB="$BASE/index.db" python3 - << "PY"
import json, os, sqlite3
ws = {
    "tabs": [
        {"id": "files:demo-files", "kind": "files", "path": "", "title": "Files", "state": ""},
        {"id": "media:Lectures/Lecture 4.mp3", "kind": "reader:media-viewer", "path": "Lectures/Lecture 4.mp3", "title": "Lecture 4", "state": ""}
    ],
    "activeId": "media:Lectures/Lecture 4.mp3",
    "layout": {
        "root": {
            "kind": "branch", "id": "root",
            "children": [
                {"kind": "pane", "id": "left", "tabs": ["files:demo-files"], "active": "files:demo-files"},
                {"kind": "pane", "id": "main", "tabs": ["media:Lectures/Lecture 4.mp3"], "active": "media:Lectures/Lecture 4.mp3"}
            ],
            "sizes": [0.24, 0.76]
        },
        "axis": "horizontal",
        "focus": "main"
    }
}
db = sqlite3.connect(os.environ["DB"])
db.execute(
    "INSERT INTO app_state (vault, key, value) VALUES (?, ?, ?) "
    "ON CONFLICT(vault, key) WHERE vault IS NOT NULL DO UPDATE SET value = excluded.value",
    (os.environ["VAULT_ID"], "editor.workspace", json.dumps(ws))
)
db.commit()
db.close()
PY

nohup "$NUMEN" \
  -index "$BASE/index.db" \
  -registry "$BASE/vaults.json" \
  -vault Physics \
  -rebuild-index \
  > "$BASE/numen.log" 2>&1 < /dev/null &
sleep 4.5

osascript -e "tell application \"System Events\" to tell process \"numen\"
  set frontmost to true
  set position of window 1 to {95, 118}
  set size of window 1 to {1280, 720}
end tell"
sleep 0.9

POS=$($D find-text "Lectures" "95,170,390,500" | sed -n "s/.*at (\([0-9]*\),\([0-9]*\)).*/\1 \2/p")
if [ -n "$POS" ]; then
  $D dblclick $POS
  sleep 0.3
fi
$D move 620 420 0.08
sleep 0.2

S5_RAW="$BASE/m_s5_rich_raw_${STAMP}.mp4"
S5_OUT="$BASE/m_s5_rich_${STAMP}.mp4"
S5_TSV="$BASE/m_s5_rich_${STAMP}.tsv"
rm -f "$S5_RAW" "$S5_OUT" "$S5_TSV"
export CURSOR_LOG="$S5_TSV"
T_START=$(now_ms)
echo -e "${T_START}\t620\t420\tmove" >> "$S5_TSV"
ffmpeg -y -f avfoundation -framerate 60 -capture_cursor 0 -i "2:none" \
  -vf "crop=2560:1440:190:236" -fps_mode cfr -r 60 -c:v h264_videotoolbox -b:v 16M -pix_fmt yuv420p \
  "$S5_RAW" > "$BASE/ff_m5_rich.log" 2>&1 &
FF_PID=$!
sleep 0.45

$D click-text "Transcribe" 0.38 "400,200,1360,820" || true
T_CLICK=$(now_ms)
# Wait until the final cue ("Landauer" / "heat") appears so the FULL multi-timestamp transcript is visible!
for w in $(seq 1 20); do
  sleep 2.0
  FOUND=$($D find-text "Landauer" "400,200,1360,820" 2>/dev/null || true)
  if echo "$FOUND" | grep -q "at ("; then
    echo "FULL_TRANSCRIPT_APPEARED at step $w"
    sleep 2.2
    break
  fi
done

T_KILL=$(now_ms)
kill -INT $FF_PID; wait $FF_PID 2>/dev/null || true
unset CURSOR_LOG

RAW_DUR_MS=$(ffprobe -v error -select_streams v:0 -show_entries stream=duration -of default=nw=1:nk=1 "$S5_RAW" | python3 -c "import sys; print(int(round(float(sys.stdin.read())*1000)))")
T_FRAME0=$((T_KILL - RAW_DUR_MS))
python3 "$BASE/build_promo.py" ramp "$S5_RAW" "$S5_OUT" "$S5_TSV" "$T_KILL" "$((T_CLICK - T_FRAME0 + 350))" "$((RAW_DUR_MS - 2200))" 12.0
ffmpeg -y -sseof -0.5 -i "$S5_OUT" -frames:v 1 "$BASE/verify_s5_rich.png" >/dev/null 2>&1

python3 "$BASE/build_promo.py" assemble "Numen Promo" "/Users/akdasa/Desktop/numen_promo_full.openscreen" \
  "Title 1 - Write your notes" "$BASE/cards/card1_${CARDS_TS}.mp4" \
  "Scene 1 - Write your notes" "$BASE/m_s1_154044.mp4" \
  "Title 2 - Navigate by meaning" "$BASE/cards/card2_${CARDS_TS}.mp4" \
  "Scene 2 - Navigate by meaning" "$BASE/m_s2_154044.mp4" \
  "Title 3 - Ask your vault" "$BASE/cards/card3_${CARDS_TS}.mp4" \
  "Scene 3 - Ask your vault" "$BASE/m_s3_154044.mp4" \
  "Title 4 - Control your vault" "$BASE/cards/card_control_${CARDS_TS}.mp4" \
  "Scene 4 - Control your vault" "$BASE/m_s4_154044.mp4" \
  "Title 5 - Listen & transcribe" "$BASE/cards/card_transcribe_${CARDS_TS}.mp4" \
  "Scene 5 - Listen & transcribe" "$S5_OUT" \
  "Title 6 - Make it yours" "$BASE/cards/card_yours_${CARDS_TS}.mp4" \
  "Scene 6 - Make it yours" "$BASE/m_s6_160303.mp4" \
  "Outro - Numen" "$BASE/cards/card4_${CARDS_TS}.mp4"

echo "RETAKE_S5_DONE"
