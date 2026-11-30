#!/bin/bash
set -euo pipefail

: "${NODE_VERSION:?NODE_VERSION is not set}"
: "${PLAYWRIGHT_VERSION:?PLAYWRIGHT_VERSION is not set}"
: "${RUNNER_VERSION:?RUNNER_VERSION is not set}"
: "${RUNNER_SHA256:?RUNNER_SHA256 is not set}"

agent_clis="${AGENT_CLIS:-@anthropic-ai/claude-code @openai/codex @google/gemini-cli}"
browsers_path=/opt/playwright
node_home="/opt/node-v$NODE_VERSION"
home="$HOME"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

log() {
  printf '%s provision.sh: %s\n' "$(date '+%H:%M:%S')" "$*"
}

fetch() {
  curl --proto '=https' --tlsv1.2 -fsSL "$@"
}

if ! xcode-select -p > /dev/null 2>&1; then
  log "installing the command line tools"
  touch /tmp/.com.apple.dt.CommandLineTools.installondemand.in-progress
  label=$(softwareupdate -l 2>&1 | sed -n 's/^\* Label: \(Command Line Tools.*\)$/\1/p' | tail -1)
  sudo softwareupdate -i "$label" --verbose
  rm -f /tmp/.com.apple.dt.CommandLineTools.installondemand.in-progress
fi
git --version

log "installing node $NODE_VERSION"
node_archive="node-v$NODE_VERSION-darwin-arm64.tar.gz"
fetch -o "$work/$node_archive" "https://nodejs.org/dist/v$NODE_VERSION/$node_archive"
fetch -o "$work/SHASUMS256.txt" "https://nodejs.org/dist/v$NODE_VERSION/SHASUMS256.txt"
(cd "$work" && grep " $node_archive\$" SHASUMS256.txt | shasum -a 256 -c -)
sudo rm -rf "$node_home"
sudo mkdir -p "$node_home"
sudo tar -C "$node_home" --strip-components=1 -xzf "$work/$node_archive"
"$node_home/bin/node" --version

log "installing the agent command line tools"
# shellcheck disable=SC2086
sudo env PATH="$node_home/bin:$PATH" npm install -g --no-fund --no-audit $agent_clis
sudo mkdir -p /usr/local/bin
for tool in "$node_home"/bin/*; do
  sudo ln -sf "$tool" "/usr/local/bin/$(basename "$tool")"
done

log "installing yt-dlp"
fetch -o "$work/yt-dlp" "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_macos"
sudo install -m 0755 "$work/yt-dlp" /usr/local/bin/yt-dlp

log "installing playwright browsers"
sudo mkdir -p "$browsers_path"
sudo env PATH="$node_home/bin:$PATH" PLAYWRIGHT_BROWSERS_PATH="$browsers_path" \
  npx --yes "playwright@$PLAYWRIGHT_VERSION" install chromium webkit
sudo chown -R "$(id -u):$(id -g)" "$browsers_path"

log "installing the actions runner $RUNNER_VERSION"
runner_archive="actions-runner-osx-arm64-$RUNNER_VERSION.tar.gz"
fetch -o "$work/$runner_archive" "https://github.com/actions/runner/releases/download/v$RUNNER_VERSION/$runner_archive"
printf '%s  %s\n' "$RUNNER_SHA256" "$work/$runner_archive" | shasum -a 256 -c -
rm -rf "$home/actions-runner"
mkdir -p "$home/actions-runner"
tar -C "$home/actions-runner" -xzf "$work/$runner_archive"
printf 'PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin\nPLAYWRIGHT_BROWSERS_PATH=%s\n' "$browsers_path" > "$home/actions-runner/.env"
test -x "$home/actions-runner/run.sh"
sudo chown -R "$(id -u):$(id -g)" "$home/.npm" 2>/dev/null || true
log "done"
