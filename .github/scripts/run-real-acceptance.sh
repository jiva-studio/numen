#!/usr/bin/env bash
# Runs a real acceptance group and prints the counts from its JSON report.
set -euo pipefail

group=$1
status=0
read -ra selected <<< "$FEATURES"
args=(--project=chromium --max-failures=0 --reporter=list,json,blob)
if [ "$group" = acceptance:stand ]; then args+=(--retries=0); fi
if [ "${#selected[@]}" -gt 0 ]; then args+=(--pass-with-no-tests); fi
npm run "$group" -- "${args[@]}" "${selected[@]}" || status=$?
if [ -s "$PLAYWRIGHT_JSON_OUTPUT_NAME" ]; then
  counts=$(jq -r '.stats | "\(.expected) passed, \(.unexpected) failed, \(.flaky) flaky, \(.skipped) skipped"' "$PLAYWRIGHT_JSON_OUTPUT_NAME")
  echo "$group: $counts" | tee -a "$GITHUB_STEP_SUMMARY"
fi
exit "$status"
