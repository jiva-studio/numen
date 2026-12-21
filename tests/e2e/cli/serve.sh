#!/bin/sh
# Keeps a vault open with numen serve, without a window and without network, and asks the todos plugin for the
# tasks of the vault on the socket of the serve, as the window does: before and after a note with a new task is
# written. A second serve is refused while the first runs, and SIGTERM ends the first.
#
#   tests/e2e/cli/serve.sh
set -eu

repo=$(cd "$(dirname "$0")/../../.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/numen-e2e.XXXXXX")
serve=
trap '[ -z "$serve" ] || kill "$serve" 2>/dev/null; rm -rf "$work"' EXIT

mkdir -p "$work/bin" "$work/stand-plugins/todos/bin" "$work/vault" "$work/config" "$work/cache"
(cd "$repo/apps/cli" && CGO_ENABLED=0 go build -o "$work/bin/numen" ./cmd/numen)
(cd "$repo/plugins/todos" && go build -o "$work/stand-plugins/todos/bin/todos" ./backend)
cp "$repo/plugins/todos/manifest.json" "$work/stand-plugins/todos/"

printf '# Hives\n\n- [ ] Check the hives\n' >"$work/vault/Hives.md"

export HOME="$work" XDG_CONFIG_HOME="$work/config" XDG_CACHE_HOME="$work/cache" NUMEN_PLUGINS_PATH="$work/stand-plugins"
socket="$work/serve.sock"

cli() { "$work/bin/numen" --registry "$work/vaults.json" --index "$work/index.db" --socket "$socket" "$@"; }

# ask posts a JSON message to a method of a plugin service on the socket of the serve.
ask() {
	curl --silent --show-error --fail --unix-socket "$socket" -H 'Content-Type: application/json' -d "$2" "http://numen/$1"
}

# wait_for runs a command until its output holds the text given, for up to 30 seconds.
wait_for() {
	want=$1
	shift
	for _ in $(seq 60); do
		if out=$("$@" 2>&1) && case $out in *"$want"*) true ;; *) false ;; esac; then
			echo "$out"
			return 0
		fi
		sleep 0.5
	done
	echo "$out"
	echo "FAIL: $* did not say: $want"
	exit 1
}

cli vault add "$work/vault" --name apiary >/dev/null

echo "\$ numen serve apiary"
cli serve apiary >"$work/serve.out" 2>"$work/serve.err" &
serve=$!
wait_for "socket $socket" cat "$work/serve.out"

echo "\$ md.numen.todos/ListTasks"
wait_for "Check the hives" ask md.numen.todos/ListTasks '{"filter":{}}'

printf '# Honey\n\n- [ ] Extract the honey\n' >"$work/vault/Honey.md"
echo "\$ md.numen.todos/ListTasks after Honey.md is written"
wait_for "Extract the honey" ask md.numen.todos/ListTasks '{"filter":{}}'

echo "\$ numen serve apiary (again)"
if again=$(cli serve apiary 2>&1); then
	echo "FAIL: a second serve started" && exit 1
fi
case $again in *"another numen serve answers"*) echo "$again" ;; *) echo "$again" && echo "FAIL: the second serve gave no reason" && exit 1 ;; esac

kill -TERM "$serve"
if ! wait "$serve"; then
	cat "$work/serve.err"
	echo "FAIL: serve did not end cleanly on SIGTERM" && exit 1
fi
serve=
[ ! -e "$socket" ] || { echo "FAIL: the socket is left after serve ended"; exit 1; }
echo "ok"
