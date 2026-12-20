#!/usr/bin/env bash
# Print only RPC lines of the sync server and the account server from disposable test data on a public runner.
set -euo pipefail

project=$1
for service in sync account; do
  container=$(docker ps -aq --filter "label=com.docker.compose.project=$project" --filter "label=com.docker.compose.service=$service") || continue
  if [ -n "$container" ]; then
    echo "--- $service"
    docker logs --tail 5000 "$container" 2>&1 | grep -iE '\bRPC\b' | tail -n 200 || true
  fi
done
