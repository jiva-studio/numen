#!/usr/bin/env bash
# Runs a real acceptance group with any further Playwright arguments, and prints the counts and the failed scenarios from its JSON report.
# usage: run-real-acceptance.sh GROUP [playwright arguments]
set -euo pipefail

group=$1
shift
status=0
read -ra selected <<< "$FEATURES"
args=(--project=chromium --max-failures=0 --reporter=list,json,blob "$@")
if [ "$group" = acceptance:stand ]; then args+=(--retries=0); fi
if [ "${#selected[@]}" -gt 0 ]; then args+=(--pass-with-no-tests); fi
npm run "$group" -- "${args[@]}" "${selected[@]}" || status=$?
if [ -s "$PLAYWRIGHT_JSON_OUTPUT_NAME" ]; then
  counts=$(jq -r '.stats | "\(.expected) passed, \(.unexpected) failed, \(.flaky) flaky, \(.skipped) skipped"' "$PLAYWRIGHT_JSON_OUTPUT_NAME")
  echo "$group${*:+ $*}: $counts" | tee -a "$GITHUB_STEP_SUMMARY"
  jq -r '.suites[] | recurse(.suites[]?) | .specs[]? | select(.ok == false) | "- \(.file): \(.title)"' "$PLAYWRIGHT_JSON_OUTPUT_NAME" | tee -a "$GITHUB_STEP_SUMMARY"
fi
exit "$status"
