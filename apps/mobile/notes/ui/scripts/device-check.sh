#!/usr/bin/env bash
# Checks Numen Sync on the phone end to end: the debug build on the arm64 emulator, the local sync server of
# tests/server with its account server, and a computer (numen-notes-debug) of the same account. Run on mridanga; it is not run by CI.
#
# The steps are the scenarios of features/mobile/sync. Covered: a note written while Numen is closed arrives when it
# opens; a note arrives while Numen is open; a large file is listed and not downloaded; an opened file is downloaded;
# the phone still lists a file after its download is removed; a file downloads again; a file is not downloaded while
# the server is away; a moved file is listed in its new place; a deleted file leaves the list; Numen asks for nothing
# when it leaves the screen; Numen asks again when it comes back; a note is sent when Numen leaves the screen; a note
# written without the network is sent later.
# Later: the vault keeps a file after its download is removed (needs a stand call that reads a file of a vault), a
# file that was not downloaded is moved on the phone and a file deleted on the phone leaves the vault (the phone has
# no move and no delete).
#
# Needs: adb, emulator, docker, node, go, jq and curl on PATH; the AVD numen-arm64; the images NUMEN_SYNC_IMAGE,
# NUMEN_SYNC_DEVTOOLS_IMAGE, NUMEN_MIGRATE_IMAGE and NUMEN_ACCOUNT_IMAGE present on the host; ANDROID_NDK_HOME and JAVA_HOME unless SKIP_BUILD=1.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../../.." && pwd)"
MOBILE="${REPO}/apps/mobile/notes"
AVD="${AVD:-numen-arm64}"
PACKAGE="md.numen.notes"
PROJECT="${PROJECT:-numen-device-check}"
SERVER_PORT="${SERVER_PORT:-18700}"
SERVER_URL="http://127.0.0.1:${SERVER_PORT}"
BUCKET_PORT=$((SERVER_PORT + 3))
ACCOUNT_PORT=$((SERVER_PORT + 5))
ACCOUNT_URL="http://127.0.0.1:${ACCOUNT_PORT}"
CDP_PORT="${CDP_PORT:-9333}"
SKIP_BUILD="${SKIP_BUILD:-0}"
KEEP_WORK="${KEEP_WORK:-0}"
SETTLE_S=10
LEAVE_S=25
# The computer reads its seeded keys only from a profile under the temporary folder Go names (TMPDIR, else /tmp), and finds
# its vault only by the resolved path; mktemp on macOS falls back to /var/folders, a link to /private/var/folders.
WORK="$(cd "$(mktemp -d "${TMPDIR:-/tmp}/device-check.XXXXXX")" && pwd -P)"
COMPUTER_VAULT="${WORK}/computer/Test"
SYNC_PLUGIN="md.numen.sync"
ACCOUNT_PLUGIN="md.numen.account"
export CDP_PORT PACKAGE

EMULATOR_PID=""
SERVER_STARTED=0
COMPUTER_PID=""
COMPUTER=""
WORDS=""
CURRENT_STEP=""

cleanup() {
  local status=$?
  if [[ ${status} -ne 0 && -n ${CURRENT_STEP} ]]; then
    echo "device-check: step '${CURRENT_STEP}' failed" >&2
  fi
  if [[ -n ${COMPUTER_PID} ]]; then
    kill "${COMPUTER_PID}" >/dev/null 2>&1 || true
  fi
  if [[ ${SERVER_STARTED} -eq 1 ]]; then
    NUMEN_SYNC_PORT_BASE="${SERVER_PORT}" "${REPO}/tests/server/stack.sh" down "${PROJECT}" >/dev/null 2>&1 || true
  fi
  if [[ -n ${EMULATOR_PID} ]]; then
    adb reverse --remove-all >/dev/null 2>&1 || true
    adb forward --remove-all >/dev/null 2>&1 || true
    adb emu kill >/dev/null 2>&1 || true
    wait "${EMULATOR_PID}" 2>/dev/null || true
  fi
  if [[ ${status} -ne 0 && ${KEEP_WORK} -eq 1 ]]; then
    echo "device-check: the logs are kept in ${WORK}" >&2
  else
    rm -rf "${WORK}"
  fi
}
trap cleanup EXIT

fail() {
  echo "device-check: $*" >&2
  exit 1
}

run_step() {
  CURRENT_STEP="$1"
  echo "device-check: ${CURRENT_STEP}"
  "$@"
}

# Runs the command every second until it succeeds, at most SECONDS seconds; fails naming WHAT otherwise.
wait_until() {
  local seconds="$1" what="$2"
  shift 2
  local deadline=$((SECONDS + seconds))
  until "$@" >/dev/null 2>&1; do
    if ((SECONDS > deadline)); then
      fail "waited ${seconds} s for ${what}"
    fi
    sleep 1
  done
}

page() {
  node "${MOBILE}/ui/scripts/device-check-page.mjs" "$@"
}

# ---------------------------------------------------------------- the setup ----------------------------------------

require_tools() {
  local tool
  for tool in adb emulator docker node go jq curl; do
    command -v "${tool}" >/dev/null || fail "${tool} is not on PATH"
  done
  if [[ ${SKIP_BUILD} -ne 1 ]]; then
    [[ -n ${ANDROID_NDK_HOME:-} ]] || fail "ANDROID_NDK_HOME is not set"
    [[ -n ${JAVA_HOME:-} ]] || fail "JAVA_HOME is not set"
  fi
}

build_debug_apk() {
  [[ ${SKIP_BUILD} -eq 1 ]] && return
  (cd "${REPO}/libs/ui/components" && npm run build)
  (cd "${REPO}/libs/ui/workbench" && npm run build)
  (cd "${REPO}/libs/ui/mobile" && npm run build)
  (cd "${REPO}/plugins/views-plex-graph" && npm run build)
  (cd "${REPO}/plugins/notes" && npm run build)
  (cd "${REPO}/plugins/editor-tables" && npm run build)
  (cd "${REPO}/plugins/editor-images" && npm run build)
  (cd "${REPO}/plugins/editor-mermaid" && npm run build)
  (cd "${REPO}/plugins/editor-math" && npm run build)
  (cd "${REPO}/plugins/editor-callouts" && npm run build)
  (cd "${REPO}/plugins/editor-embeds" && npm run build)
  (cd "${REPO}/plugins/editor-web-embeds" && npm run build)
  (cd "${REPO}/plugins/tools-taxonomy" && npm run build)
  (cd "${REPO}/plugins/tools-history" && npm run build)
  make -C "${MOBILE}" core TARGETS=android/arm64 ANDROID_NDK_HOME="${ANDROID_NDK_HOME}"
  (cd "${MOBILE}/ui" && npm run build && npx cap sync android)
  (cd "${MOBILE}/android" && ./gradlew assembleDebug)
}

build_computer() {
  [[ ${SKIP_BUILD} -eq 1 ]] && return
  make -C "${REPO}" lib_workbench_build app_desktop_notes_build plugins_build_debug
  (cd "${REPO}/apps/desktop" && go build -tags numen_debug -o numen-notes-debug ./notes/cmd/numen-notes)
  go build -C "${REPO}/tools/syncaccount" -o bin/syncaccount .
}

is_booted() {
  [[ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" == "1" ]]
}

# The storage of an application opens once the screen lock of the phone has been passed after the boot.
is_unlocked() {
  [[ "$(adb shell getprop sys.user.0.ce_available 2>/dev/null | tr -d '\r')" == "true" ]]
}

start_emulator() {
  if adb devices | grep -q '^emulator-'; then
    fail "an emulator runs already; this check starts its own and stops only that one"
  fi
  emulator -avd "${AVD}" -no-window -no-audio -no-snapshot-save >"${WORK}/emulator.log" 2>&1 &
  EMULATOR_PID=$!
  adb wait-for-device
  wait_until 300 "the emulator to boot" is_booted
  wait_until 300 "the screen lock of the emulator to be passed" is_unlocked
}

start_server() {
  local image
  for image in "${NUMEN_SYNC_IMAGE:-}" "${NUMEN_SYNC_DEVTOOLS_IMAGE:-}" "${NUMEN_MIGRATE_IMAGE:-}" "${NUMEN_ACCOUNT_IMAGE:-}"; do
    [[ -n ${image} ]] || fail "NUMEN_SYNC_IMAGE, NUMEN_SYNC_DEVTOOLS_IMAGE, NUMEN_MIGRATE_IMAGE and NUMEN_ACCOUNT_IMAGE must name the server images on this host"
    docker image inspect "${image}" >/dev/null 2>&1 || fail "the image ${image} is not on this host"
  done
  SERVER_STARTED=1
  local settings
  settings="$(NUMEN_SYNC_PORT_BASE="${SERVER_PORT}" "${REPO}/tests/server/stack.sh" fresh "${PROJECT}")"
  eval "${settings}"
  [[ ${NUMEN_SYNC_TEST_URL} == "${SERVER_URL}" ]] || fail "the stack names itself ${NUMEN_SYNC_TEST_URL}, not ${SERVER_URL}"
  [[ ${NUMEN_ACCOUNT_TEST_URL:-} == "${ACCOUNT_URL}" ]] || fail "the stack runs no account server at ${ACCOUNT_URL}"
}

forward_server_ports() {
  adb reverse "tcp:${SERVER_PORT}" "tcp:${SERVER_PORT}"
  adb reverse "tcp:${BUCKET_PORT}" "tcp:${BUCKET_PORT}"
  adb reverse "tcp:${ACCOUNT_PORT}" "tcp:${ACCOUNT_PORT}"
}

seed_account() {
  "${REPO}/tools/syncaccount/bin/syncaccount" seed -label "device-check $$ $(date +%s)" -sign-in-server "${ACCOUNT_URL}" \
    -out "${WORK}/seed" -plan prod_basic -payment "${NUMEN_SYNC_TEST_PAYMENT_URL}"
  WORDS="$(jq -r '.words | join(" ")' "${WORK}/seed/identity.json")"
}

# Prints the settings both devices have: for Numen Sync the server, the sign-in server, the root key, and a short
# interval and removal delay; for Numen Account, which completes a restore from the words, the account server.
write_sync_settings() {
  jq -n --arg server "${SERVER_URL}" --arg signIn "${ACCOUNT_URL}" --arg root "${NUMEN_SYNC_TEST_ROOT_KEY}" \
    --arg plugin "${SYNC_PLUGIN}" --arg account "${ACCOUNT_PLUGIN}" \
    '{v: 1, ($plugin): {server: $server, signInServer: $signIn, epochRootKey: $root, syncIntervalSeconds: 1, removalDelaySeconds: 1},
      ($account): {server: $signIn}}'
}

get_computer_settings_folder() {
  if [[ "$(uname)" == "Darwin" ]]; then
    echo "${WORK}/computer/home/Library/Application Support/numen"
  else
    echo "${WORK}/computer/config/numen"
  fi
}

write_computer_keys() {
  local folder="$1" seed="${WORK}/seed/identity.json"
  mkdir -m 700 "${folder}/credentials" "${folder}/identity"
  (umask 077 && jq -c '.computers.first.credentials' "${seed}" >"${folder}/credentials/credentials.json")
  (umask 077 && jq -r '.chain' "${seed}" | base64 -d >"${folder}/identity/chain.bin")
}

read_computer_port() {
  grep -oE 'listening on https://127\.0\.0\.1:[0-9]+' "${WORK}/computer.log" | head -n 1 | sed 's/.*://'
}

start_computer() {
  local state="${WORK}/computer" folder
  mkdir -p "${state}"/{config,cache,data,state,home/run} "${COMPUTER_VAULT}"
  folder="$(get_computer_settings_folder)"
  mkdir -p "${folder}"
  write_computer_keys "${folder}"
  write_sync_settings | jq '. + {app: {keys: {credentialsFile: "plaintext"}}}' >"${folder}/numen.json"
  XDG_CONFIG_HOME="${state}/config" XDG_CACHE_HOME="${state}/cache" XDG_DATA_HOME="${state}/data" \
    XDG_STATE_HOME="${state}/state" HOME="${state}/home" XDG_RUNTIME_DIR="${state}/home/run" \
    DBUS_SESSION_BUS_ADDRESS="" NUMEN_PLUGINS_PATH="${REPO}/plugins" \
    NUMEN_DEBUG_TLS_CERT="${state}/cert.pem" NUMEN_DEBUG_TLS_KEY="${state}/key.pem" \
    "${REPO}/apps/desktop/numen-notes-debug" -debug-http-addr=127.0.0.1:0 -vault="${COMPUTER_VAULT}" >"${WORK}/computer.log" 2>&1 &
  COMPUTER_PID=$!
  wait_until 60 "the computer to listen" read_computer_port
  COMPUTER="https://127.0.0.1:$(read_computer_port)"
}

call_computer() {
  curl -sSfk -X POST -H 'Content-Type: application/json' -d "$2" "${COMPUTER}/${SYNC_PLUGIN}/$1"
}

get_computer_vault_id() {
  call_computer ListVaults '{}' | jq -er '.vaults[] | select(.name == "Test") | .id'
}

is_listed_remote() {
  call_computer ListRemoteVaults '{}' | jq -e '.vaults[]? | select(.name == "Test")' >/dev/null
}

sync_computer_vault() {
  wait_until 60 "the computer to list the vault Test" get_computer_vault_id
  local id
  id="$(get_computer_vault_id)"
  call_computer ConnectVault "$(jq -nc --arg id "${id}" '{vaultId: $id, mode: "new"}')" >/dev/null
  wait_until 60 "the account to list the vault Test" is_listed_remote
}

install_debug_apk() {
  adb uninstall "${PACKAGE}" >/dev/null 2>&1 || true
  adb install "${MOBILE}/android/app/build/outputs/apk/debug/app-debug.apk"
  write_sync_settings >"${WORK}/phone-settings.json"
  adb shell "run-as ${PACKAGE} sh -c 'mkdir -p files && cat > files/numen.json'" <"${WORK}/phone-settings.json"
  adb shell am start -n "${PACKAGE}/.MainActivity" >/dev/null
}

get_app_pid() {
  adb shell pidof "${PACKAGE}" | tr -d '\r'
}

has_webview_socket() {
  local pid
  pid="$(get_app_pid)"
  [[ -n ${pid} ]] && adb shell cat /proc/net/unix | grep -q "webview_devtools_remote_${pid}"
}

connect_webview() {
  wait_until 60 "the WebView of ${PACKAGE} to open its devtools socket" has_webview_socket
  adb forward --remove "tcp:${CDP_PORT}" >/dev/null 2>&1 || true
  adb forward "tcp:${CDP_PORT}" "localabstract:webview_devtools_remote_$(get_app_pid)"
  page ready
}

restore_identity() {
  page restore "${WORDS}"
}

connect_phone_vault() {
  page connect Test
}

# ---------------------------------------------------------------- the helpers --------------------------------------

write_computer_note() {
  printf '%s\n' "$2" >"${COMPUTER_VAULT}/$1.md"
}

write_computer_file() {
  mkdir -p "$(dirname "${COMPUTER_VAULT}/$1")"
  head -c $(($2 * 1024 * 1024)) /dev/urandom >"${COMPUTER_VAULT}/$1"
}

move_computer_file() {
  mkdir -p "$(dirname "${COMPUTER_VAULT}/$2")"
  mv "${COMPUTER_VAULT}/$1" "${COMPUTER_VAULT}/$2"
}

delete_computer_file() {
  rm "${COMPUTER_VAULT}/$1"
}

has_computer_text() {
  grep -qF -- "$2" "${COMPUTER_VAULT}/$1.md"
}

expect_computer_note() {
  wait_until 30 "the note $1 on the computer to read $2" has_computer_text "$1" "$2"
}

read_phone_file() {
  adb shell "run-as ${PACKAGE} cat 'files/vault/$1'"
}

has_phone_text() {
  read_phone_file "$1.md" | grep -qF -- "$2"
}

expect_phone_note() {
  wait_until 60 "the note $1 on the phone to read $2" has_phone_text "$1" "$2"
}

has_phone_file() {
  adb shell "run-as ${PACKAGE} test -e 'files/vault/$1'"
}

lacks_phone_file() {
  ! has_phone_file "$1"
}

expect_phone_lacks() {
  if has_phone_file "$1"; then
    fail "the phone holds $1"
  fi
}

has_phone_size() {
  [[ "$(adb shell "run-as ${PACKAGE} stat -c %s 'files/vault/$1'" | tr -d '\r')" == "$2" ]]
}

expect_phone_size() {
  wait_until 60 "$1 on the phone to be $2 bytes" has_phone_size "$1" "$2"
}

has_view_start() {
  adb logcat -d -s ActivityTaskManager:I | grep -F "act=android.intent.action.VIEW" |
    grep -qF "dat=content://${PACKAGE}.fileprovider/"
}

# A tap on a file that is not a note starts another app on it through the file provider of Numen, as the log of the
# phone shows; then Numen is brought back. The log is cleared first, so a start found is this one.
expect_opened_outside() {
  adb logcat -c
  page open "$1"
  wait_until 60 "another app to open $1" has_view_start
  open_app
}

compose_server() {
  NUMEN_SYNC_PORT_SERVER="${SERVER_PORT}" NUMEN_SYNC_PORT_PAYMENT=$((SERVER_PORT + 1)) \
    NUMEN_SYNC_PORT_CONTROL=$((SERVER_PORT + 2)) NUMEN_SYNC_PORT_BUCKET="${BUCKET_PORT}" \
    NUMEN_SYNC_PORT_STAND=$((SERVER_PORT + 4)) NUMEN_SYNC_PORT_ACCOUNT="${ACCOUNT_PORT}" \
    COMPOSE_PROFILES=account NUMEN_SYNC_WEBHOOK_PORT=8792 \
    docker compose -p "${PROJECT}" -f "${REPO}/tests/server/compose.yaml" "$@"
}

stop_sync_server() {
  compose_server stop --timeout 2 sync
}

start_sync_server() {
  compose_server up --detach --wait sync
}

leave_app() {
  adb shell input keyevent KEYCODE_HOME
}

open_app() {
  adb shell am start -n "${PACKAGE}/.MainActivity" >/dev/null
  connect_webview
}

close_app() {
  adb shell am force-stop "${PACKAGE}"
}

forget_note() {
  rm -f "${COMPUTER_VAULT}/$1.md"
  wait_until 60 "the phone to drop the note $1" lacks_phone_file "$1.md"
}

# ---------------------------------------------------------------- the checks ---------------------------------------

check_note_while_closed() {
  close_app
  write_computer_note "Shopping list" milk
  open_app
  expect_phone_note "Shopping list" milk
}

check_note_while_open() {
  forget_note "Shopping list"
  write_computer_note "Shopping list" milk
  expect_phone_note "Shopping list" milk
}

check_large_file_listed() {
  write_computer_file Books/Guide.pdf 5
  page expect-listed Books/Guide.pdf
  page expect-marker Books/Guide.pdf "Not downloaded"
  expect_phone_lacks Books/Guide.pdf
}

check_open_on_tap() {
  expect_opened_outside Books/Guide.pdf
  page expect-marker Books/Guide.pdf none
  expect_phone_size Books/Guide.pdf 5242880
}

check_remove_download() {
  page remove-download Books/Guide.pdf
  page expect-listed Books/Guide.pdf
  page expect-marker Books/Guide.pdf "Not downloaded"
  expect_phone_lacks Books/Guide.pdf
}

check_download_again() {
  expect_opened_outside Books/Guide.pdf
  expect_phone_size Books/Guide.pdf 5242880
  page remove-download Books/Guide.pdf
}

# Runs before the file is first downloaded: the phone keeps the bytes of a removed download and fills the file from
# them without the server.
check_server_away_on_open() {
  stop_sync_server
  local status=0
  {
    page expect-open-error Books/Guide.pdf "Can't connect right now" &&
      expect_phone_lacks Books/Guide.pdf
  } || status=$?
  start_sync_server
  return "${status}"
}

check_moved_file() {
  move_computer_file Books/Guide.pdf Archive/Guide.pdf
  page expect-listed Archive/Guide.pdf
  page expect-not-listed Books/Guide.pdf
}

check_deleted_file() {
  delete_computer_file Archive/Guide.pdf
  page expect-not-listed Archive/Guide.pdf
}

check_no_changes_after_leave() {
  forget_note "Shopping list"
  leave_app
  sleep "${LEAVE_S}"
  write_computer_note "Shopping list" milk
  sleep "${SETTLE_S}"
  expect_phone_lacks "Shopping list.md"
}

check_changes_on_return() {
  open_app
  expect_phone_note "Shopping list" milk
}

check_note_sent_on_leave() {
  page edit-note "Shopping list.md" bread
  leave_app
  expect_computer_note "Shopping list" bread
  open_app
}

check_note_sent_after_outage() {
  stop_sync_server
  local status=0
  page edit-note "Shopping list.md" eggs || status=$?
  start_sync_server
  [[ ${status} -eq 0 ]] || return "${status}"
  expect_computer_note "Shopping list" eggs
}

main() {
  run_step require_tools
  run_step build_debug_apk
  run_step build_computer
  run_step start_emulator
  run_step start_server
  run_step forward_server_ports
  run_step seed_account
  run_step start_computer
  run_step sync_computer_vault
  run_step install_debug_apk
  run_step connect_webview
  run_step restore_identity
  run_step connect_phone_vault
  run_step check_note_while_closed
  run_step check_note_while_open
  run_step check_large_file_listed
  run_step check_server_away_on_open
  run_step check_open_on_tap
  run_step check_remove_download
  run_step check_download_again
  run_step check_moved_file
  run_step check_deleted_file
  run_step check_no_changes_after_leave
  run_step check_changes_on_return
  run_step check_note_sent_on_leave
  run_step check_note_sent_after_outage
  CURRENT_STEP=""
  echo "device-check: every step passed"
}

main "$@"
