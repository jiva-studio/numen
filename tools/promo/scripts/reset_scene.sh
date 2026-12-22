#!/bin/bash
set -e
SCENE="${1:-scene1}"
VAULT_ID="01JPHYS1CS0000000000000001"
BASE="/tmp/numen-promo"

pkill -f "/Users/akdasa/Projects/jiva-studio/numen/worktrees/promo-build/Numen.app/Contents/MacOS/numen" 2>/dev/null || true
sleep 0.8

rm -rf "$BASE/vault"
cp -R "$BASE/template/Physics" "$BASE/vault"
mkdir -p "$BASE/vault/.numen"
echo "{\"v\": 1, \"id\": \"$VAULT_ID\"}" > "$BASE/vault/.numen/config.json"

if [ "$SCENE" = "scene2" ] || [ "$SCENE" = "scene3" ] || [ "$SCENE" = "scene4" ]; then
cat >> "$BASE/vault/Physics/Entropy.md" << "ENTROPY_MORE"

## Where the two meet

[[Maxwell's demon]] appears to lower entropy for nothing, violating [[The second law]]. It does not: sorting means knowing which molecule is which, and the knowing is paid for when memory is cleared.

- [[Boltzmann 1877]] — Über die Beziehung, p. 373
- [[Shannon 1948]] — the same logarithm, in bits
- [[Free energy]] — work available at constant temperature
ENTROPY_MORE
fi

cat > "$BASE/vaults.json" << JSON
{
  "v": 1,
  "last": "$VAULT_ID",
  "vaults": [
    {
      "id": "$VAULT_ID",
      "name": "Physics",
      "path": "$BASE/vault"
    }
  ]
}
JSON

# Bootstrap index.db if not yet initialized
if [ ! -f "$BASE/index.db" ]; then
  nohup /Users/akdasa/Projects/jiva-studio/numen/worktrees/promo-build/Numen.app/Contents/MacOS/numen \
    -index "$BASE/index.db" \
    -registry "$BASE/vaults.json" \
    -vault Physics \
    > "$BASE/numen.log" 2>&1 < /dev/null &
  sleep 4
  pkill -f "/Users/akdasa/Projects/jiva-studio/numen/worktrees/promo-build/Numen.app/Contents/MacOS/numen" 2>/dev/null || true
  sleep 0.8
fi

# Inject exact workspace layout for the requested scene into app_state
SCENE="$SCENE" VAULT_ID="$VAULT_ID" DB="$BASE/index.db" python3 - << "PY"
import json, os, sqlite3

scene = os.environ["SCENE"]
vid = os.environ["VAULT_ID"]
db = sqlite3.connect(os.environ["DB"])

if scene == "scene1":
    # Files (24%) | Entropy.md (76%)
    ws = {
        "tabs": [
            {"id": "files:demo-files", "kind": "files", "path": "", "title": "Files", "state": ""},
            {"id": "note:Physics/Entropy.md", "kind": "note", "path": "Physics/Entropy.md", "title": "Entropy", "state": ""}
        ],
        "activeId": "note:Physics/Entropy.md",
        "layout": {
            "root": {
                "kind": "branch", "id": "root",
                "children": [
                    {"kind": "pane", "id": "left", "tabs": ["files:demo-files"], "active": "files:demo-files"},
                    {"kind": "pane", "id": "main", "tabs": ["note:Physics/Entropy.md"], "active": "note:Physics/Entropy.md"}
                ],
                "sizes": [0.24, 0.76]
            },
            "axis": "horizontal",
            "focus": "main"
        }
    }
elif scene == "scene2":
    # Plex (58%) | Entropy.md (42%)
    ws = {
        "tabs": [
            {"id": "plex:demo-plex", "kind": "plex", "path": "Physics/Entropy.md", "title": "Entropy", "state": "{\"focus\":\"Physics/Entropy.md\"}"},
            {"id": "note:Physics/Entropy.md", "kind": "note", "path": "Physics/Entropy.md", "title": "Entropy", "state": ""}
        ],
        "activeId": "plex:demo-plex",
        "layout": {
            "root": {
                "kind": "branch", "id": "root",
                "children": [
                    {"kind": "pane", "id": "main", "tabs": ["plex:demo-plex"], "active": "plex:demo-plex"},
                    {"kind": "pane", "id": "right", "tabs": ["note:Physics/Entropy.md"], "active": "note:Physics/Entropy.md"}
                ],
                "sizes": [0.58, 0.42]
            },
            "axis": "horizontal",
            "focus": "main"
        }
    }
elif scene == "scene4":
    # Scene 4: Plex (58%) | Agent (42%) — Grow your vault live!
    ws = {
        "tabs": [
            {"id": "plex:demo-plex", "kind": "plex", "path": "Physics/Entropy.md", "title": "Entropy", "state": "{\"focus\":\"Physics/Entropy.md\"}"},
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
else:
    # Scene 3: Entropy.md (64%) | Agent (36%)
    ws = {
        "tabs": [
            {"id": "note:Physics/Entropy.md", "kind": "note", "path": "Physics/Entropy.md", "title": "Entropy", "state": ""},
            {"id": "agent:demo-agent", "kind": "agent", "path": "", "title": "Agent", "state": "{\"question\":\"\",\"turns\":[],\"model\":null}"}
        ],
        "activeId": "agent:demo-agent",
        "layout": {
            "root": {
                "kind": "branch", "id": "root",
                "children": [
                    {"kind": "pane", "id": "main", "tabs": ["note:Physics/Entropy.md"], "active": "note:Physics/Entropy.md"},
                    {"kind": "pane", "id": "aside", "tabs": ["agent:demo-agent"], "active": "agent:demo-agent"}
                ],
                "sizes": [0.64, 0.36]
            },
            "axis": "horizontal",
            "focus": "aside"
        }
    }

db.execute(
    "INSERT INTO app_state (vault, key, value) VALUES (?, ?, ?) "
    "ON CONFLICT(vault, key) WHERE vault IS NOT NULL DO UPDATE SET value = excluded.value",
    (vid, "editor.workspace", json.dumps(ws))
)
db.commit()
db.close()
print(f"INJECTED LAYOUT: {scene}")
PY

nohup /Users/akdasa/Projects/jiva-studio/numen/worktrees/promo-build/Numen.app/Contents/MacOS/numen \
  -index "$BASE/index.db" \
  -registry "$BASE/vaults.json" \
  -vault Physics \
  -rebuild-index \
  > "$BASE/numen.log" 2>&1 < /dev/null &

sleep 4
