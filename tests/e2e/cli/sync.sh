#!/bin/sh
# Two computers of one person, each run from the command line alone, against the sync stack of tests/server and the fake
# Compute server: the first makes an identity, buys a plan and syncs its vault; the second restores the identity from
# the recovery words and connects the synced vault; a note written on the first arrives on the second. Then the first
# asks a question through Numen Compute with numen chat.
#
#   eval "$(make -s sync_stack_env)" && tests/e2e/cli/sync.sh
set -eu

: "${NUMEN_SYNC_TEST_URL:?run make sync_stack_up, then eval \"\$(make -s sync_stack_env)\"}"
: "${NUMEN_ACCOUNT_TEST_URL:?the stack runs no account server}"
: "${NUMEN_SYNC_TEST_ROOT_KEY:?}" "${NUMEN_SYNC_TEST_PAYMENT_URL:?}"

repo=$(cd "$(dirname "$0")/../../.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/numen-e2e.XXXXXX")
pids=
fake=
trap 'for pid in $pids $fake; do kill "$pid" 2>/dev/null || true; done; rm -rf "$work"' EXIT

mkdir -p "$work/bin"
(cd "$repo/apps/cli" && CGO_ENABLED=0 go build -o "$work/bin/numen" ./cmd/numen)
# The host runs no plugin binary from a temporary folder, so the plugins are built where they lie.
for plugin in numen-account numen-sync numen-compute; do
	(cd "$repo/plugins/$plugin" && mkdir -p bin && go build -o "bin/$plugin" ./backend)
done
(cd "$repo/plugins/numen-compute" && go build -o "$work/bin/fakecompute" ./backend/cmd/fakecompute)

"$work/bin/fakecompute" -any-session >"$work/compute.out" 2>"$work/compute.err" &
fake=$!
for _ in $(seq 50); do [ -s "$work/compute.out" ] && break; sleep 0.1; done
compute=$(head -n 1 "$work/compute.out")

export NUMEN_PLUGINS_PATH="$repo/plugins"

# computer prepares the home of one computer: its settings name the servers of the stack and keep the keys in a file.
computer() {
	home="$work/$1"
	mkdir -p "$home/config/numen" "$home/vault"
	cat >"$home/config/numen/numen.json" <<-EOF
		{"v":1,
		 "app":{"keys":{"credentialsFile":"plaintext"}},
		 "md.numen.account":{"server":"$NUMEN_ACCOUNT_TEST_URL"},
		 "md.numen.sync":{"server":"$NUMEN_SYNC_TEST_URL","signInServer":"$NUMEN_ACCOUNT_TEST_URL","epochRootKey":"$NUMEN_SYNC_TEST_ROOT_KEY",
		  "syncIntervalSeconds":1,"removalDelaySeconds":1,"downloadOnDemand":false},
		 "md.numen.compute":{"server":"$compute","signInServer":"$NUMEN_ACCOUNT_TEST_URL"}}
	EOF
}

# become replaces the shell it runs in with numen run as one computer.
become() {
	home="$work/$1"
	shift
	export HOME="$home" XDG_CONFIG_HOME="$home/config" XDG_DATA_HOME="$home/data" XDG_CACHE_HOME="$home/cache"
	exec "$work/bin/numen" --index "$home/index.db" --socket "$home/serve.sock" "$@"
}

# on runs numen as one computer.
on() { (become "$@"); }

# serve keeps the vault of one computer open in the background. The process it starts is numen itself, so a SIGTERM
# sent to it reaches numen.
serve() {
	(become "$1" serve meadow >"$work/$1/serve.out" 2>"$work/$1/serve.err") &
	pids="$pids $!"
	wait_for "socket" cat "$work/$1/serve.out"
}

sync_call() { computer_name=$1 method=$2 && shift 2 && on "$computer_name" plugin call md.numen.sync md.numen.sync "$method" "$@"; }
account_call() { computer_name=$1 method=$2 && shift 2 && on "$computer_name" plugin call md.numen.account md.numen.account "$method" "$@"; }

# print_logs prints what the serve of one computer reported and the recent log entries of its plugins.
print_logs() {
	echo "--- serve of the $1 computer"
	tail -n 40 "$work/$1/serve.err"
	echo "--- log of the $1 computer"
	printf '\000\000\000\000\002{}' | curl --silent --max-time 3 --unix-socket "$work/$1/serve.sock" \
		-H 'Content-Type: application/connect+json' --data-binary @- http://numen/numen.v1.LogService/WatchLogs |
		tr -c '[:print:]\n' '\n' | grep -v '^$' | tail -c 20000 || true
}

# wait_for runs a command until its output holds the text given, for up to a minute.
wait_for() {
	want=$1
	shift
	for _ in $(seq 120); do
		if out=$("$@" 2>&1) && case $out in *"$want"*) true ;; *) false ;; esac; then
			echo "$out"
			return 0
		fi
		sleep 0.5
	done
	echo "$out"
	for name in first second; do [ ! -f "$work/$name/serve.err" ] || print_logs "$name"; done
	echo "FAIL: $* did not say: $want"
	exit 1
}

fail() { echo "FAIL: $*" && exit 1; }

# now_ms prints the time in milliseconds, or in whole seconds where date has no %N.
now_ms() {
	t=$(date +%s%N)
	case $t in *N) echo $(($(date +%s) * 1000)) ;; *) echo $((t / 1000000)) ;; esac
}

# step prints how long the step before took and names the next one.
started=
step() {
	[ -z "$started" ] || echo "  took $(($(now_ms) - started)) ms"
	[ $# -eq 0 ] || echo "\$ $*"
	started=$(now_ms)
}

computer first
computer second
printf '# Meadow\n\nThe bees forage on clover.\n' >"$work/first/vault/Meadow.md"
# Numen Sync sends a file once its last change is 10 seconds old. Hives.md below waits for that; this note is older.
touch -t 202601010000 "$work/first/vault/Meadow.md"
on first vault add "$work/first/vault" --name meadow >/dev/null
on second vault add "$work/second/vault" --name meadow >/dev/null

step "numen identity create (first computer)"
created=$(on first identity create)
words=$(echo "$created" | sed -n 's/^words *//p')
account=$(echo "$created" | sed -n 's/^account *//p')
[ "$(echo "$words" | wc -w)" -eq 12 ] || fail "identity create printed no 12 words: $created"
echo "account $account"

step "numen serve meadow (first computer)"
serve first

step "md.numen.account CreateCheckout, paid at the payment stand-in"
plan=$(account_call first ListPlans | jq -r '.plans[0].id')
[ -n "$plan" ] && [ "$plan" != null ] || fail "the account server sells no plan"
checkout=$(account_call first CreateCheckout "{\"plan\":\"$plan\",\"requestId\":\"cli-checkout-1\"}" | jq -r '.checkoutUrl' | sed -n 's/.*[?&]_ptxn=\([^&]*\).*/\1/p')
[ -n "$checkout" ] || fail "CreateCheckout gave no payment page"
curl --silent --show-error --fail -X POST "$NUMEN_SYNC_TEST_PAYMENT_URL/pay?checkout=$checkout&period_end=$(($(date +%s) + 30 * 24 * 3600))" >/dev/null
wait_for '"phase":"active"' account_call first GetSubscription

step "md.numen.sync ConnectVault (first computer, new)"
vault=$(sync_call first ListVaults | jq -r '.vaults[] | select(.name == "meadow") | .id')
# The first ConnectVault chooses Numen Sync and wakes its sign-in; it answers that the plan does not allow syncing until
# the sign-in has read the paid plan.
wait_for "{}" sync_call first ConnectVault "{\"vaultId\":\"$vault\",\"mode\":\"new\"}"
wait_for '"state":"connected"' sync_call first ListVaults

step "numen identity restore (second computer)"
echo "$words" | on second identity restore
serve second
wait_for "account $account" on second identity show

step "md.numen.sync ConnectVault (second computer, existing)"
remote=$(wait_for meadow sync_call second ListRemoteVaults | tail -n 1 | jq -r '.vaults[] | select(.name == "meadow") | .remoteId')
[ -n "$remote" ] || fail "the second computer does not see the synced vault"
local_vault=$(sync_call second ListVaults | jq -r '.vaults[] | select(.name == "meadow") | .id')
wait_for "{}" sync_call second ConnectVault "{\"vaultId\":\"$local_vault\",\"mode\":\"existing\",\"remoteId\":\"$remote\"}"
wait_for "clover" cat "$work/second/vault/Meadow.md"

step "Hives.md written on the first computer"
stamp="hives-$(date +%s)"
printf '# Hives\n\n%s\n' "$stamp" >"$work/first/vault/Hives.md"
wait_for "$stamp" cat "$work/second/vault/Hives.md"

step "numen chat (first computer)"
wait_for "heard: How are the bees?" on first chat "How are the bees?"

step "SIGTERM to both serves"
for pid in $pids; do kill -TERM "$pid"; done
for pid in $pids; do wait "$pid" || fail "a process did not end cleanly on SIGTERM"; done
pids=
step
echo "ok"
