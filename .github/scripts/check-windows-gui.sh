#!/usr/bin/env bash
# Usage: check-windows-gui.sh <exe>...
# Fails unless each <exe> is a Windows window program (PE subsystem 2). Windows opens a console
# window beside a console program (subsystem 3) that is started from the Start menu.
set -euo pipefail

for exe in "$@"; do
  header=$(od -An -tu4 -j60 -N4 "$exe" | tr -d ' ')
  subsystem=$(od -An -tu2 -j$((header + 92)) -N2 "$exe" | tr -d ' ')
  if [[ $subsystem != 2 ]]; then
    echo "::error::$exe has PE subsystem ${subsystem:-none}, want 2 (a window program); link it with -H windowsgui" >&2
    exit 1
  fi
done
