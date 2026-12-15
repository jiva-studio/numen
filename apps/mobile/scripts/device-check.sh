#!/usr/bin/env bash
# Checks the phone against the arm64 emulator by hand: the notes list, the plex, synced notes, leaving and returning.
# Run on mridanga with the toolchain of the bbt environment. It is not run by CI.
#
# The steps are the scenarios of features/mobile/sync and features/mobile/notes-and-graph.feature. Each step is
# a function; a step that is not written yet fails the run with its name.
#
# Needs: ANDROID_SDK_ROOT, JAVA_HOME, adb and emulator on PATH, the AVD numen-arm64, node with playwright,
# and a sync server the emulator reaches at 10.0.2.2.
set -euo pipefail

AVD="${AVD:-numen-arm64}"
SERVER_PORT="${SERVER_PORT:-18700}"
# The emulator reaches the host at 10.0.2.2. Cleartext is allowed to that address by the debug network config only.
SERVER_URL="http://10.0.2.2:${SERVER_PORT}"
PACKAGE="md.numen.spike"
WORK="$(mktemp -d)"
trap 'cleanup' EXIT

cleanup() {
  adb emu kill >/dev/null 2>&1 || true
  [[ -n "${SERVER_PID:-}" ]] && kill "${SERVER_PID}" >/dev/null 2>&1 || true
  rm -rf "${WORK}"
}

todo() {
  echo "device-check: step '$1' is not written yet" >&2
  exit 2
}

start_emulator() { todo start_emulator; }          # emulator -avd "$AVD" -no-window; adb wait-for-device
start_server() { todo start_server; }              # the sync server on SERVER_PORT with a vault "Test" holding the note "Cooking"
install_debug_apk() { todo install_debug_apk; }    # make -C apps/mobile debug; adb install -r
restore_identity() { todo restore_identity; }      # debug build only: recovery words by an intent extra
connect_webview() { todo connect_webview; }        # adb forward of the webview devtools socket; playwright connectOverCDP
check_notes_listed_once() { todo check_notes_listed_once; }   # the vault opens with "Cooking"; the Notes tab has one row for "Cooking" and one for "Bread"
check_open_and_keep() { todo check_open_and_keep; }           # tap the row "Cooking"; write "pepper"; Keep; the core reads "pepper" from Cooking.md
check_plex_shows_child() { todo check_plex_shows_child; }     # "Bread" a child of "Cooking"; open "Cooking"; the Plex tab shows "Cooking" in focus and the child "Bread"
check_open_from_plex() { todo check_open_from_plex; }         # in the Plex tab double tap "Bread"; the note sheet shows "Bread"
check_synced_note_listed() { todo check_synced_note_listed; } # the computer writes "Soup" into "Test" and syncs; the Notes tab lists "Soup" once, without a restart
check_synced_note_in_plex() { todo check_synced_note_in_plex; } # the computer writes "Soup" as a child of "Cooking"; the Plex tab on "Cooking" shows the child "Soup"
check_leave_stops_stream() { todo check_leave_stops_stream; } # adb shell input keyevent KEYCODE_HOME; the server counts 0 open streams
check_return_restarts_stream() { todo check_return_restarts_stream; } # adb shell monkey -p "$PACKAGE" 1; the server counts 1 open stream

main() {
  start_emulator
  start_server
  install_debug_apk
  restore_identity
  connect_webview
  check_notes_listed_once
  check_open_and_keep
  check_plex_shows_child
  check_open_from_plex
  check_synced_note_listed
  check_synced_note_in_plex
  check_leave_stops_stream
  check_return_restarts_stream
  echo "device-check: every step passed"
}

main "$@"
