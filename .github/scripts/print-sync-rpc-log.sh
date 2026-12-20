#!/usr/bin/env bash
# Print only RPC lines of the sync server and the account server from disposable test data on a public runner: every
# line of a call that did not end ok, then the last calls.
set -euo pipefail

project=$1
for service in sync account; do
  container=$(docker ps -aq --filter "label=com.docker.compose.project=$project" --filter "label=com.docker.compose.service=$service") || continue
  if [ -n "$container" ]; then
    calls=$(docker logs "$container" 2>&1 | grep -iE '\bRPC\b' || true)
    echo "--- $service: calls that did not end ok"
    grep -v '"code":"ok"' <<< "$calls" | tail -n 300 || true
    echo "--- $service: last calls"
    tail -n 200 <<< "$calls"
  fi
done
