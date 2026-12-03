#!/bin/bash
export PATH=/opt/homebrew/bin:/usr/sbin:/usr/bin:/bin
exec > /tmp/numen-promo/master.out 2>&1
D=/tmp/numen-demo/demo_driver
BASE=/tmp/numen-promo
STAMP=$(date +%H%M%S)
CARDS_TS=151610
VAULT_ID="01JPHYSICS0000000000000001"
NUMEN="/Users/akdasa/Projects/jiva-studio/numen/worktrees/promo-build/Numen.app/Contents/MacOS/numen"

now_ms() { python3 -c "import time; print(int(time.time()*1000))"; }

nohup caffeinate -u -t 360 >/dev/null 2>&1 </dev/null &
osascript -e "tell application \"System Events\" to set visible of process \"Terminal\" to false"
pkill -f "Openscreen" 2>/dev/null || true

# ==========================================================
# SCENE 1: Write your notes (~4.9s, clean title bar, selective tags, wikilinks)
# ==========================================================
echo "=== SCENE 1 ==="
"$BASE/reset_scene.sh" scene1
osascript -e "tell application \"System Events\" to tell process \"numen\"
  set frontmost to true
  set position of window 1 to {95, 118}
  set size of window 1 to {1280, 720}
end tell"
sleep 0.9

for DIR in "Physics" "Computation"; do
  POS=$($D find-text "$DIR" "95,170,390,450" | sed -n "s/.*at (\([0-9]*\),\([0-9]*\)).*/\1 \2/p")
  if [ -n "$POS" ]; then
    $D dblclick $POS
    sleep 0.25
  fi
done
$D move 210 310 0.08
sleep 0.2

S1_RAW="$BASE/m_s1_raw_${STAMP}.mp4"
S1_OUT="$BASE/m_s1_${STAMP}.mp4"
S1_TSV="$BASE/m_s1_${STAMP}.tsv"
rm -f "$S1_RAW" "$S1_OUT" "$S1_TSV"
export CURSOR_LOG="$S1_TSV"
T_START=$(now_ms)
echo -e "${T_START}\t210\t310\tmove" >> "$S1_TSV"
ffmpeg -y -f avfoundation -framerate 60 -capture_cursor 0 -i "2:none" \
  -vf "crop=2560:1440:190:236" -fps_mode cfr -r 60 -c:v h264_videotoolbox -b:v 16M -pix_fmt yuv420p \
  "$S1_RAW" > "$BASE/ff_m1.log" 2>&1 &
FF_PID=$!
sleep 0.35

$D move 520 390 0.35
sleep 0.22
$D click 520 390
sleep 0.1
osascript -e "tell application \"System Events\" to key code 125 using command down"
osascript -e "tell application \"System Events\" to key code 36"
osascript -e "tell application \"System Events\" to key code 36"

T_TYPE_START=$(now_ms)
$D type "## Where the two meet" 8
osascript -e "tell application \"System Events\" to key code 36"
osascript -e "tell application \"System Events\" to key code 36"
$D type "[[Maxwell's demon]] appears to lower entropy for nothing, violating [[The second law]]. It does not: sorting means knowing which molecule is which, and the knowing is paid for when memory is cleared." 3
osascript -e "tell application \"System Events\" to key code 36"
osascript -e "tell application \"System Events\" to key code 36"
$D type "- [[Boltzmann 1877]] — Über die Beziehung, p. 373" 5
osascript -e "tell application \"System Events\" to key code 36"
$D type "[[Shannon 1948]] — the same logarithm, in bits" 5
osascript -e "tell application \"System Events\" to key code 36"
$D type "[[Free energy]] — work available at constant temperature" 5
osascript -e "tell application \"System Events\" to key code 36"
osascript -e "tell application \"System Events\" to key code 36"
T_TYPE_END=$(now_ms)
sleep 1.0

T_KILL=$(now_ms)
kill -INT $FF_PID; wait $FF_PID 2>/dev/null || true
unset CURSOR_LOG

RAW_DUR_MS=$(ffprobe -v error -select_streams v:0 -show_entries stream=duration -of default=nw=1:nk=1 "$S1_RAW" | python3 -c "import sys; print(int(round(float(sys.stdin.read())*1000)))")
T_FRAME0=$((T_KILL - RAW_DUR_MS))
python3 "$BASE/build_promo.py" ramp "$S1_RAW" "$S1_OUT" "$S1_TSV" "$T_KILL" "$((T_TYPE_START - T_FRAME0))" "$((T_TYPE_END - T_FRAME0))" 3.2

# ==========================================================
# SCENE 2: Navigate by meaning (~6.5s, clean title bar, selective tags, siblings, linked tabs)
# ==========================================================
echo "=== SCENE 2 ==="
"$BASE/reset_scene.sh" scene2
osascript -e "tell application \"System Events\" to tell process \"numen\"
  set frontmost to true
  set position of window 1 to {95, 118}
  set size of window 1 to {1280, 720}
end tell"
sleep 0.9

$D rclick 155 160
sleep 0.35
LINK_POS=$($D find-text "Link with tab" "95,150,450,420" | sed -n "s/.*at (\([0-9]*\),\([0-9]*\)).*/\1 \2/p")
if [ -n "$LINK_POS" ]; then
  $D move $LINK_POS 0.1
  sleep 0.35
  $D click $LINK_POS
  sleep 0.35
  $D click-text "Entropy" 0.1 "200,150,700,500" || true
  sleep 0.35
fi
osascript -e "tell application \"System Events\" to key code 53"
sleep 0.25

$D move 460 460 0.08
sleep 0.2

S2_OUT="$BASE/m_s2_${STAMP}.mp4"
S2_TSV="$BASE/m_s2_${STAMP}.tsv"
rm -f "$S2_OUT" "$S2_TSV"
export CURSOR_LOG="$S2_TSV"
T_START=$(now_ms)
echo -e "${T_START}\t460\t460\tmove" >> "$S2_TSV"
ffmpeg -y -f avfoundation -framerate 60 -capture_cursor 0 -i "2:none" \
  -vf "crop=2560:1440:190:236" -fps_mode cfr -r 60 -c:v h264_videotoolbox -b:v 16M -pix_fmt yuv420p \
  "$S2_OUT" > "$BASE/ff_m2.log" 2>&1 &
FF_PID=$!
sleep 0.45

GRAPH_S2="100,190,820,820"
for NODE in "Maxwell" "The second law" "Statistical"; do
  $D click-text "$NODE" 0.36 "$GRAPH_S2" "card" || true
  sleep 0.95
done
sleep 0.35

T_KILL=$(now_ms)
kill -INT $FF_PID; wait $FF_PID 2>/dev/null || true
unset CURSOR_LOG
python3 "$BASE/build_promo.py" plain "$S2_OUT" "$S2_TSV" "$T_KILL"

# ==========================================================
# SCENE 3: Ask your vault (~6.0s, clean title bar, read-only Q&A)
# ==========================================================
echo "=== SCENE 3 ==="
"$BASE/reset_scene.sh" scene3
osascript -e "tell application \"System Events\" to tell process \"numen\"
  set frontmost to true
  set position of window 1 to {95, 118}
  set size of window 1 to {1280, 720}
end tell"
sleep 0.9

$D move 1100 720 0.08
sleep 0.2

S3_RAW="$BASE/m_s3_raw_${STAMP}.mp4"
S3_OUT="$BASE/m_s3_${STAMP}.mp4"
S3_TSV="$BASE/m_s3_${STAMP}.tsv"
rm -f "$S3_RAW" "$S3_OUT" "$S3_TSV"
export CURSOR_LOG="$S3_TSV"
T_START=$(now_ms)
echo -e "${T_START}\t1100\t720\tmove" >> "$S3_TSV"
ffmpeg -y -f avfoundation -framerate 60 -capture_cursor 0 -i "2:none" \
  -vf "crop=2560:1440:190:236" -fps_mode cfr -r 60 -c:v h264_videotoolbox -b:v 16M -pix_fmt yuv420p \
  "$S3_RAW" > "$BASE/ff_m3.log" 2>&1 &
FF_PID=$!
sleep 0.35

$D click-text "Ask about the vault" 0.35 "900,650,1360,830" || { $D move 1080 740 0.35; sleep 0.22; $D click 1080 740; }
sleep 0.15
$D type "What does this note leave out?" 14
sleep 0.18
osascript -e "tell application \"System Events\" to key code 36"
T_SEND=$(now_ms)
sleep 14.0

T_KILL=$(now_ms)
kill -INT $FF_PID; wait $FF_PID 2>/dev/null || true
unset CURSOR_LOG

RAW_DUR_MS=$(ffprobe -v error -select_streams v:0 -show_entries stream=duration -of default=nw=1:nk=1 "$S3_RAW" | python3 -c "import sys; print(int(round(float(sys.stdin.read())*1000)))")
T_FRAME0=$((T_KILL - RAW_DUR_MS))
python3 "$BASE/build_promo.py" ramp "$S3_RAW" "$S3_OUT" "$S3_TSV" "$T_KILL" "$((T_SEND - T_FRAME0 + 400))" "$((RAW_DUR_MS - 2200))" 12.0

# ==========================================================
# SCENE 4: Control your vault (~7.5s, blank 1-note Plex -> full graph live!)
# ==========================================================
echo "=== SCENE 4 ==="
pkill -f "$NUMEN" 2>/dev/null || true
sleep 0.8

rm -rf "$BASE/vault"
mkdir -p "$BASE/vault"
cat > "$BASE/vault/Entropy.md" << "MD"
---
tags:
  - Core
---
# Entropy

How many arrangements a state could have been made of, counted the same way in a gas and in a message.
MD

VAULT_ID="$VAULT_ID" DB="$BASE/index.db" python3 - << "PY"
import json, os, sqlite3
ws = {
    "tabs": [
        {"id": "plex:demo-plex", "kind": "plex", "path": "Entropy.md", "title": "Entropy", "state": "{\"focus\":\"Entropy.md\"}"},
        {"id": "agent:demo-agent", "kind": "agent", "path": "", "title": "Agent", "state": "{\"question\":\"\",\"turns\":[],\"model\":null}"}
    ],
    "activeId": "agent:demo-agent",
    "layout": {
        "root": {
            "kind": "branch", "id": "root",
            "children": [
                {"kind": "pane", "id": "main", "tabs": ["plex:demo-plex"], "active": "plex:demo-plex"},
                {"kind": "pane", "id": "aside", "tabs": ["agent:demo-agent"], "active": "agent:demo-agent"}
            ],
            "sizes": [0.58, 0.42]
        },
        "axis": "horizontal",
        "focus": "aside"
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

$D move 1080 720 0.08
sleep 0.2

S4_RAW="$BASE/m_s4_raw_${STAMP}.mp4"
S4_OUT="$BASE/m_s4_${STAMP}.mp4"
S4_TSV="$BASE/m_s4_${STAMP}.tsv"
rm -f "$S4_RAW" "$S4_OUT" "$S4_TSV"
export CURSOR_LOG="$S4_TSV"
T_START=$(now_ms)
echo -e "${T_START}\t1080\t720\tmove" >> "$S4_TSV"
ffmpeg -y -f avfoundation -framerate 60 -capture_cursor 0 -i "2:none" \
  -vf "crop=2560:1440:190:236" -fps_mode cfr -r 60 -c:v h264_videotoolbox -b:v 16M -pix_fmt yuv420p \
  "$S4_RAW" > "$BASE/ff_m4.log" 2>&1 &
FF_PID=$!
sleep 0.4

$D click-text "Ask about the vault" 0.30 "840,650,1360,830" || { $D move 1040 740 0.30; sleep 0.22; $D click 1040 740; }
sleep 0.12
T_S4_TYPE=$(now_ms)
$D type "Build a map around Entropy: add parent Thermodynamics, children The second law and Landauer's principle, sibling Statistical mechanics under Thermodynamics, and jump Maxwell's demon, with a few tags." 4
sleep 0.15
osascript -e "tell application \"System Events\" to key code 36"
T_SEND=$(now_ms)
sleep 34.0

T_KILL=$(now_ms)
kill -INT $FF_PID; wait $FF_PID 2>/dev/null || true
unset CURSOR_LOG

RAW_DUR_MS=$(ffprobe -v error -select_streams v:0 -show_entries stream=duration -of default=nw=1:nk=1 "$S4_RAW" | python3 -c "import sys; print(int(round(float(sys.stdin.read())*1000)))")
T_FRAME0=$((T_KILL - RAW_DUR_MS))
python3 "$BASE/build_promo.py" ramp "$S4_RAW" "$S4_OUT" "$S4_TSV" "$T_KILL" "$((T_SEND - T_FRAME0 + 300))" "$((RAW_DUR_MS - 2200))" 14.0

# ==========================================================
# ASSEMBLE MASTER 9-CLIP OPENSCREEN PROJECT (borderRadius=18, clean title bar!)
# ==========================================================
python3 "$BASE/build_promo.py" assemble "Numen Promo" "/Users/akdasa/Desktop/numen_promo_full.openscreen" \
  "Title 1 - Write your notes" "$BASE/cards/card1_${CARDS_TS}.mp4" \
  "Scene 1 - Write your notes" "$S1_OUT" \
  "Title 2 - Navigate by meaning" "$BASE/cards/card2_${CARDS_TS}.mp4" \
  "Scene 2 - Navigate by meaning" "$S2_OUT" \
  "Title 3 - Ask your vault" "$BASE/cards/card3_${CARDS_TS}.mp4" \
  "Scene 3 - Ask your vault" "$S3_OUT" \
  "Title 4 - Control your vault" "$BASE/cards/card_control_${CARDS_TS}.mp4" \
  "Scene 4 - Control your vault" "$S4_OUT" \
  "Outro - Numen" "$BASE/cards/card4_${CARDS_TS}.mp4"

ffmpeg -y -ss 0.3 -i "$S2_OUT" -frames:v 1 "$BASE/verify_master_s2.png" >/dev/null 2>&1
ffmpeg -y -sseof -0.5 -i "$S4_OUT" -frames:v 1 "$BASE/verify_master_s4.png" >/dev/null 2>&1
echo "MASTER_DONE"
