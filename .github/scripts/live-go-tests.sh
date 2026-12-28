#!/usr/bin/env bash
# Runs the Go tests of plugins/numen-sync with the given go test arguments, writes a count line to the job summary, and prints the failing output only when a test failed.
# usage: live-go-tests.sh LABEL [go test arguments]
# OWN_STACK_TESTS names a file that gets the package and the name of each test skipped for want of a stack of its own, one a line.
set -euo pipefail

label=$1
shift
out=${RUNNER_TEMP:-/tmp}/go-test-$$.json
summary=${GITHUB_STEP_SUMMARY:-/dev/null}

status=0
(cd plugins/numen-sync && go test -json "$@") >"$out" || status=$?
count() { jq -s --arg action "$1" '[.[] | select(.Action == $action and .Test != null)] | length' "$out"; }
echo "$label: $(count pass) passed, $(count fail) failed, $(count skip) skipped" | tee -a "$summary"
if [ -n "${OWN_STACK_TESTS:-}" ]; then
  jq -r 'select(.Action == "output" and .Test != null and (.Output | contains("no own sync stack: set NUMEN_SYNC_OWN_STACK_URL")))
    | [.Package, (.Test | split("/")[0])] | @tsv' "$out" | sort -u >"$OWN_STACK_TESTS"
fi
jq -r 'select((.Action == "pass" or .Action == "fail" or .Action == "skip") and .Test != null) | "\(.Action) \(.Package) \(.Test)"' "$out" | grep -E 'usecase/(commit|pull)|adapter/cloud' || true
if [ "$status" -ne 0 ]; then
  jq -r 'select(.Action == "output") | .Output' "$out" | grep -vE '^(=== |\s*--- (PASS|SKIP)|PASS$|ok )' || true
fi
rm -f "$out"
exit "$status"
