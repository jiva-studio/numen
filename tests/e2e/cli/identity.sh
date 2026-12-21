#!/bin/sh
# Makes an identity with numen on one installation, shows it and its devices, and starts the restore of its recovery words
# on a second one, with the keys in the plaintext key file of each installation and no network.
#
# The run stops on a machine with a keychain the core would reach, a macOS one or a secret service on the session bus:
# the keys would go to the keychain of the person running it, not to the files of the run.
#
#   tests/e2e/cli/identity.sh
set -eu

if [ "$(uname)" != Linux ]; then
	echo "FAIL: the keys would go to the keychain of this machine; run this on Linux"
	exit 1
fi
if [ -n "${DBUS_SESSION_BUS_ADDRESS:-}" ] || [ -S "/run/user/$(id -u)/bus" ]; then
	if ! command -v busctl >/dev/null || busctl --user list 2>/dev/null | grep -q org.freedesktop.secrets; then
		echo "FAIL: a secret service may answer on the session bus; run this where none does, as CI does"
		exit 1
	fi
fi

repo=$(cd "$(dirname "$0")/../../.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/numen-e2e.XXXXXX")
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/bin"
(cd "$repo/apps/cli" && CGO_ENABLED=0 go build -o "$work/bin/numen" ./cmd/numen)

# Each installation has its own home, config and cache folders, and keeps its keys in a plaintext file.
for device in first second; do
	mkdir -p "$work/$device/config/numen"
	printf '{"v":1,"app":{"keys":{"credentialsFile":"plaintext"}}}\n' >"$work/$device/config/numen/numen.json"
done
export NUMEN_PLUGINS_PATH="$work/no-plugins"

on() {
	device=$1
	shift
	HOME="$work/$device" XDG_CONFIG_HOME="$work/$device/config" XDG_CACHE_HOME="$work/$device/cache" \
		XDG_RUNTIME_DIR="$work/$device" "$work/bin/numen" "$@"
}

# expect fails unless the text holds the line given.
expect() {
	case $2 in
	*"$1"*) ;;
	*) echo "$2" && echo "FAIL: no \"$1\"" && exit 1 ;;
	esac
}

echo "\$ numen identity create"
created=$(on first identity create)
echo "$created" | grep -v '^words'
words=$(echo "$created" | sed -n 's/^words *//p')
[ "$(echo "$words" | wc -w)" -eq 12 ] || { echo "FAIL: identity create printed no 12 words"; exit 1; }
account=$(echo "$created" | sed -n 's/^account *//p')
[ -s "$work/first/config/numen/credentials/credentials.json" ] || { echo "FAIL: the key file of the first installation is empty"; exit 1; }

echo "\$ numen identity show"
shown=$(on first identity show)
echo "$shown"
expect "account $account" "$shown"

echo "\$ numen identity devices"
devices=$(on first identity devices)
echo "$devices"
expect "(this device)" "$devices"

echo "\$ numen identity create (again)"
if again=$(on first identity create 2>&1); then
	echo "FAIL: a second identity create succeeded" && exit 1
fi
expect "already has an identity" "$again"

echo "\$ numen identity restore < words"
restored=$(echo "$words" | on second identity restore)
echo "$restored"
expect "restore started" "$restored"
grep -q pending-restore "$work/second/config/numen/credentials/credentials.json" ||
	{ echo "FAIL: the key file of the second installation holds no pending restore"; exit 1; }

echo "\$ numen identity restore < other words"
if wrong=$(echo "bees make honey" | on second identity restore 2>&1); then
	echo "FAIL: identity restore took words that are no recovery words" && exit 1
fi
expect "recovery words are not valid" "$wrong"
echo "ok"
