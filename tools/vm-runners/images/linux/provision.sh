#!/bin/bash
set -euo pipefail

: "${NODE_VERSION:?NODE_VERSION is not set}"
: "${PLAYWRIGHT_VERSION:?PLAYWRIGHT_VERSION is not set}"
: "${RUNNER_VERSION:?RUNNER_VERSION is not set}"
: "${RUNNER_SHA256:?RUNNER_SHA256 is not set}"

src="$(cd "$(dirname "$0")" && pwd)"
runner_user="${RUNNER_USER:-$(id -un)}"
runner_home="$(getent passwd "$runner_user" | cut -d: -f6)"
agent_clis="${AGENT_CLIS:-@anthropic-ai/claude-code @openai/codex @google/gemini-cli}"
yt_dlp_version="${YT_DLP_VERSION:-latest}"
browsers_path=/opt/playwright
node_home="/opt/node-v$NODE_VERSION"

log() {
  printf '%s provision.sh: %s\n' "$(date '+%H:%M:%S')" "$*"
}

fetch() {
  curl --proto '=https' --tlsv1.2 -fsSL "$@"
}

. /etc/os-release
case "${ID}:${ID_LIKE:-}" in
  debian:* | ubuntu:* | *:*debian*) manager=apt ;;
  fedora:* | *:*fedora* | rhel:*) manager=dnf ;;
  arch:* | *:*arch*) manager=pacman ;;
  *)
    echo "unsupported distribution: $ID" >&2
    exit 1
    ;;
esac
log "distribution $ID, package manager $manager"

packages=$(grep -vE '^\s*(#|$)' "$src/packages/$manager.txt")

log "installing system packages"
case "$manager" in
  apt)
    export DEBIAN_FRONTEND=noninteractive
    sudo -E apt-get update -q
    # shellcheck disable=SC2086
    sudo -E apt-get install -y -q --no-install-recommends $packages
    ;;
  dnf)
    # shellcheck disable=SC2086
    sudo dnf install -y -q $packages
    ;;
  pacman)
    # shellcheck disable=SC2086
    sudo pacman -Syu --noconfirm --needed $packages
    ;;
esac

log "installing node $NODE_VERSION"
case "$(uname -m)" in
  aarch64 | arm64) node_arch=arm64 ;;
  x86_64) node_arch=x64 ;;
  *)
    echo "unsupported architecture: $(uname -m)" >&2
    exit 1
    ;;
esac
node_archive="node-v$NODE_VERSION-linux-$node_arch.tar.xz"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fetch -o "$work/$node_archive" "https://nodejs.org/dist/v$NODE_VERSION/$node_archive"
fetch -o "$work/SHASUMS256.txt" "https://nodejs.org/dist/v$NODE_VERSION/SHASUMS256.txt"
(cd "$work" && grep " $node_archive\$" SHASUMS256.txt | sha256sum -c -)
sudo rm -rf "$node_home"
sudo mkdir -p "$node_home"
sudo tar -C "$node_home" --strip-components=1 -xJf "$work/$node_archive"
"$node_home/bin/node" --version

log "installing the agent command line tools"
# shellcheck disable=SC2086
sudo env PATH="$node_home/bin:$PATH" npm install -g --no-fund --no-audit $agent_clis
for tool in "$node_home"/bin/*; do
  sudo ln -sf "$tool" "/usr/local/bin/$(basename "$tool")"
done

log "installing yt-dlp"
case "$node_arch" in
  arm64) yt_dlp_asset=yt-dlp_linux_aarch64 ;;
  x64) yt_dlp_asset=yt-dlp_linux ;;
esac
if [ "$yt_dlp_version" = latest ]; then
  yt_dlp_url="https://github.com/yt-dlp/yt-dlp/releases/latest/download/$yt_dlp_asset"
else
  yt_dlp_url="https://github.com/yt-dlp/yt-dlp/releases/download/$yt_dlp_version/$yt_dlp_asset"
fi
fetch -o "$work/yt-dlp" "$yt_dlp_url"
sudo install -m 0755 "$work/yt-dlp" /usr/local/bin/yt-dlp

log "installing playwright browsers"
sudo mkdir -p "$browsers_path"
sudo env PATH="$node_home/bin:$PATH" PLAYWRIGHT_BROWSERS_PATH="$browsers_path" \
  npx --yes "playwright@$PLAYWRIGHT_VERSION" install chromium
sudo chown -R "$runner_user" "$browsers_path"

log "installing the actions runner $RUNNER_VERSION"
case "$node_arch" in
  arm64) runner_arch=arm64 ;;
  x64) runner_arch=x64 ;;
esac
runner_archive="actions-runner-linux-$runner_arch-$RUNNER_VERSION.tar.gz"
fetch -o "$work/$runner_archive" "https://github.com/actions/runner/releases/download/v$RUNNER_VERSION/$runner_archive"
printf '%s  %s\n' "$RUNNER_SHA256" "$work/$runner_archive" | sha256sum -c -
sudo -u "$runner_user" rm -rf "$runner_home/actions-runner"
sudo mkdir -p "$runner_home/actions-runner"
sudo tar -C "$runner_home/actions-runner" -xzf "$work/$runner_archive"
sudo chown -R "$runner_user" "$runner_home/actions-runner"
sudo -u "$runner_user" tee "$runner_home/actions-runner/.env" >/dev/null <<EOF
PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
PLAYWRIGHT_BROWSERS_PATH=$browsers_path
EOF
test -x "$runner_home/actions-runner/run.sh"
log "done"
