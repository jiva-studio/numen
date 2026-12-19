#!/usr/bin/env bash
# Brings the test stack of the real sync server and the real account server up and down, and prints the settings the tests read.
# Usage: stack.sh {up|down|env} [PROJECT] | stack.sh fresh PROJECT [COMPOSE_FILE] | stack.sh resolve
# The six published ports are NUMEN_SYNC_PORT_BASE (default 8787) and the next five: the server, the payment page, the payment control, the bucket, the stand control, the account server. A stack beside another takes a different project name and base.
# The account server runs when its image can be read: NUMEN_ACCOUNT_IMAGE, or ghcr.io/jiva-studio/numen-account:main when the registry has it. Without it the stack runs the sync server alone, the
# payment webhooks go to the sync server, and env prints no NUMEN_ACCOUNT_TEST_URL, so the tests that sign in skip.
# fresh drops the containers and volumes of the named project, then brings it up again from COMPOSE_FILE (default: compose.yaml here) and prints its settings.
# The real server cannot delete uploaded files, so a stack that ran a full test run holds gigabytes in its bucket; fresh empties it.
# resolve prints export lines that pin the images to digests of one numen-cloud commit: numen-sync:main, and numen-sync-devtools, numen-migrate and, once the registry has
# numen-account:main, numen-account tagged sha-<the commit in the label org.opencontainers.image.revision of that numen-sync>. After `eval "$(stack.sh resolve)"` every up and fresh uses
# those; without it the images are the newest main. resolve waits for each tag NUMEN_SYNC_RESOLVE_TRIES times (default 40),
# NUMEN_SYNC_RESOLVE_INTERVAL seconds apart (default 30), then fails naming the commit. It needs docker buildx, jq and read access to ghcr.io.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
project=${2:-numen-sync-test}
file=$here/compose.yaml
registry=ghcr.io/jiva-studio
access_error="::error title=No access to the server images::The images cannot be read. Add the repository jiva-studio/numen with Read in the package settings of numen-sync, numen-sync-devtools and numen-migrate (Packages, package settings, Manage Actions access), or log in to ghcr.io with a token that can read them."

# Whether an image reference names a digest; any other image named in the environment is a local build.
is_pinned() { [[ $1 == *@sha256:* ]]; }

# Turns on the profile of the account server when its image is named in the environment or the registry has numen-account:main, and sends the payment webhooks to it.
choose_account() {
  if [ -n "${NUMEN_ACCOUNT_IMAGE:-}" ] || docker buildx imagetools inspect "$registry/numen-account:main" --format '{{json .Manifest}}' > /dev/null 2>&1; then
    export COMPOSE_PROFILES=account NUMEN_SYNC_WEBHOOK_PORT=8792
  else
    echo "no account server: $registry/numen-account:main cannot be read and NUMEN_ACCOUNT_IMAGE is not set; the stack runs the sync server alone" >&2
  fi
}

# Pulls the newest main of the private packages, or the digests the environment pins. An image named by a tag in the environment is not pulled.
pull_images() {
  local services=()
  if [ -z "${NUMEN_SYNC_IMAGE:-}" ] && [ -z "${NUMEN_SYNC_DEVTOOLS_IMAGE:-}" ] && [ -z "${NUMEN_MIGRATE_IMAGE:-}" ] && [ -z "${NUMEN_ACCOUNT_IMAGE:-}" ]; then
    compose pull --quiet || { echo "$access_error" >&2; exit 1; }
    return
  fi
  if [ -z "${NUMEN_SYNC_IMAGE:-}" ] || is_pinned "$NUMEN_SYNC_IMAGE"; then
    services+=(sync)
  fi
  if [ -z "${NUMEN_SYNC_DEVTOOLS_IMAGE:-}" ] || is_pinned "$NUMEN_SYNC_DEVTOOLS_IMAGE"; then
    services+=(keys payment stand)
  fi
  if [ -z "${NUMEN_MIGRATE_IMAGE:-}" ] || is_pinned "$NUMEN_MIGRATE_IMAGE"; then
    services+=(migrate)
  fi
  if [ "${COMPOSE_PROFILES:-}" = account ] && { [ -z "${NUMEN_ACCOUNT_IMAGE:-}" ] || is_pinned "$NUMEN_ACCOUNT_IMAGE"; }; then
    services+=(account)
  fi
  if [ ${#services[@]} -eq 0 ]; then
    echo "using the images named in the environment; nothing is pulled" >&2
    return
  fi
  compose pull --quiet "${services[@]}" || { echo "$access_error" >&2; exit 1; }
}

base=${NUMEN_SYNC_PORT_BASE:-8787}
export NUMEN_SYNC_PORT_SERVER=$base NUMEN_SYNC_PORT_PAYMENT=$((base + 1)) NUMEN_SYNC_PORT_CONTROL=$((base + 2)) NUMEN_SYNC_PORT_BUCKET=$((base + 3)) NUMEN_SYNC_PORT_STAND=$((base + 4)) NUMEN_SYNC_PORT_ACCOUNT=$((base + 5))

compose() { docker compose -p "$project" -f "$file" "$@"; }

print_env() {
  local root
  local stand=http://127.0.0.1:$NUMEN_SYNC_PORT_STAND
  root=$(curl --silent --show-error --fail --retry 10 --retry-connrefused --retry-delay 1 "$stand/root-key" | jq -r .root_key)
  echo "export NUMEN_SYNC_TEST_URL=http://127.0.0.1:$NUMEN_SYNC_PORT_SERVER"
  echo "export NUMEN_SYNC_TEST_ROOT_KEY=$root"
  echo "export NUMEN_SYNC_TEST_PAYMENT_URL=http://127.0.0.1:$NUMEN_SYNC_PORT_CONTROL"
  echo "export NUMEN_SYNC_TEST_BUCKET_URL=http://127.0.0.1:$NUMEN_SYNC_PORT_BUCKET"
  echo "export NUMEN_SYNC_TEST_STAND_URL=$stand"
  if curl --silent --output /dev/null --max-time 5 "http://127.0.0.1:$NUMEN_SYNC_PORT_ACCOUNT/"; then
    echo "export NUMEN_ACCOUNT_TEST_URL=http://127.0.0.1:$NUMEN_SYNC_PORT_ACCOUNT"
  fi
}

# Prints the digest of the image index of a reference, which names the image on every platform.
get_digest() {
  local digest
  digest=$(docker buildx imagetools inspect "$1" --format '{{json .Manifest}}' | jq -r .digest)
  if [[ ! $digest =~ ^sha256:[0-9a-f]{64}$ ]]; then
    echo "no digest for $1: '$digest'" >&2
    return 1
  fi
  printf '%s\n' "$digest"
}

# Prints the numen-cloud commit an image was built from, from its label org.opencontainers.image.revision.
get_revision() {
  local revision
  revision=$(docker buildx imagetools inspect "$1" --format '{{json .Image}}' |
    jq -r 'if has("config") then . else .["linux/amd64"] end | .config.Labels["org.opencontainers.image.revision"] // empty')
  if [[ ! $revision =~ ^[0-9a-f]{40}$ ]]; then
    echo "$1 has no commit in the label org.opencontainers.image.revision: '$revision'" >&2
    return 1
  fi
  printf '%s\n' "$revision"
}

# Prints the digest of the image tag of the server commit, waiting while the tag is missing.
wait_for_digest() {
  local tag=$1 revision=$2 digest try=1
  local tries=${NUMEN_SYNC_RESOLVE_TRIES:-40} interval=${NUMEN_SYNC_RESOLVE_INTERVAL:-30}
  until digest=$(get_digest "$tag" 2> "$errors"); do
    if ! grep -q 'not found' "$errors"; then
      cat "$errors" >&2
      echo "$access_error" >&2
      exit 1
    fi
    if [ "$try" -ge "$tries" ]; then
      echo "::error title=No image of the server commit::numen-sync:main is the numen-cloud commit $revision, and $tag is still missing after $tries tries." >&2
      exit 1
    fi
    echo "waiting for $tag ($try of $tries)" >&2
    try=$((try + 1))
    sleep "$interval"
  done
  printf '%s\n' "$digest"
}

resolve_images() {
  local server revision devtools migrate account
  server=$(get_digest "$registry/numen-sync:main") || { echo "$access_error" >&2; exit 1; }
  revision=$(get_revision "$registry/numen-sync@$server")
  errors=$(mktemp)
  trap 'rm -f "$errors"' EXIT
  devtools=$(wait_for_digest "$registry/numen-sync-devtools:sha-$revision" "$revision")
  migrate=$(wait_for_digest "$registry/numen-migrate:sha-$revision" "$revision")
  echo "export NUMEN_SYNC_IMAGE=$registry/numen-sync@$server"
  echo "export NUMEN_SYNC_DEVTOOLS_IMAGE=$registry/numen-sync-devtools@$devtools"
  echo "export NUMEN_MIGRATE_IMAGE=$registry/numen-migrate@$migrate"
  if get_digest "$registry/numen-account:main" > /dev/null 2>&1; then
    account=$(wait_for_digest "$registry/numen-account:sha-$revision" "$revision")
    echo "export NUMEN_ACCOUNT_IMAGE=$registry/numen-account@$account"
  else
    echo "no image $registry/numen-account:main: the stand runs no account server" >&2
  fi
  echo "export NUMEN_SYNC_SOURCE_SHA=$revision"
}

case "${1:-}" in
  up)
    choose_account
    pull_images
    compose up --detach --wait --quiet-pull
    ;;
  down)
    COMPOSE_PROFILES=account compose down --volumes
    ;;
  env)
    print_env
    ;;
  fresh)
    if [ -z "${2:-}" ]; then
      echo "fresh needs the project name: stack.sh fresh PROJECT [COMPOSE_FILE]" >&2
      exit 2
    fi
    file=${3:-$file}
    choose_account
    pull_images
    echo "removing the containers and volumes of the project $project:" >&2
    compose ps --all --format '  container {{.Name}} ({{.Service}})' >&2
    docker volume ls --filter "label=com.docker.compose.project=$project" --format '  volume {{.Name}}' >&2
    COMPOSE_PROFILES=account compose down --volumes --remove-orphans
    compose up --detach --wait --quiet-pull
    print_env
    ;;
  resolve)
    resolve_images
    ;;
  *)
    echo "usage: stack.sh {up|down|env} [PROJECT] | stack.sh fresh PROJECT [COMPOSE_FILE] | stack.sh resolve" >&2
    exit 2
    ;;
esac
