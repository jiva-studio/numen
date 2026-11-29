#!/usr/bin/env bash
# Print only RPC lines from disposable test data on a public runner.
set -euo pipefail

project=$1
container=$(docker ps -aq --filter "label=com.docker.compose.project=$project" --filter label=com.docker.compose.service=sync) || exit 0
if [ -n "$container" ]; then
  docker logs --tail 5000 "$container" 2>&1 | grep -iE '\bRPC\b' | tail -n 200 || true
fi
