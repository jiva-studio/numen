#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
temp=$(mktemp -d)
trap 'rm -r "$temp"' EXIT

# The registry is a folder: a file per reference holds its digest, and <digest reference>.revision the commit of its label.
cat > "$temp/docker" <<'DOCKER'
#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  compose)
    printf '%s %s\n' "$6" "$3" >> "$STACK_TEST_CALLS"
    printf '%s %s %s %s | %s\n' "$6" "${NUMEN_SYNC_IMAGE:-}" "${NUMEN_SYNC_DEVTOOLS_IMAGE:-}" "${NUMEN_MIGRATE_IMAGE:-}" "${*:7}" >> "$STACK_TEST_IMAGES"
    printf '%s image=%s profiles=%s webhooks=%s\n' "$6" "${NUMEN_ACCOUNT_IMAGE:-}" "${COMPOSE_PROFILES:-}" "${NUMEN_SYNC_WEBHOOK_PORT:-}" >> "$STACK_TEST_ACCOUNT"
    ;;
  volume) ;;
  buildx)
    printf '%s\n' "$4" >> "$STACK_TEST_INSPECTED"
    entry=$STACK_TEST_REGISTRY/$(tr '/:@' '___' <<< "$4")
    if [ ! -f "$entry" ]; then
      echo "ERROR: $4: not found" >&2
      exit 1
    fi
    case "$6" in
      '{{json .Manifest}}') printf '{"digest":"%s"}\n' "$(cat "$entry")" ;;
      '{{json .Image}}') printf '{"linux/amd64":{"config":{"Labels":{"org.opencontainers.image.revision":"%s"}}},"linux/arm64":{"config":{}}}\n' "$(cat "$entry.revision")" ;;
      *) exit 2 ;;
    esac
    ;;
  *) exit 2 ;;
esac
DOCKER
chmod +x "$temp/docker"
# The stand answers the root key with the address it was asked at, and the account server answers when STACK_TEST_ACCOUNT_UP is set.
cat > "$temp/curl" <<'CURL'
#!/usr/bin/env bash
case "${*: -1}" in
  http://127.0.0.1:18792/) [ -n "${STACK_TEST_ACCOUNT_UP:-}" ] || exit 7 ;;
  *) printf '{"root_key":"key-of-%s"}\n' "${*: -1}" ;;
esac
CURL
chmod +x "$temp/curl"
mkdir "$temp/registry"
export PATH="$temp:$PATH" STACK_TEST_CALLS="$temp/calls" STACK_TEST_IMAGES="$temp/images" STACK_TEST_ACCOUNT="$temp/account" \
  STACK_TEST_INSPECTED="$temp/inspected" STACK_TEST_REGISTRY="$temp/registry"
export NUMEN_SYNC_IMAGE=test NUMEN_SYNC_DEVTOOLS_IMAGE=test NUMEN_MIGRATE_IMAGE=test NUMEN_SYNC_PORT_BASE=18787

registry=ghcr.io/jiva-studio
server_a=sha256:$(printf 'a%.0s' {1..64})
server_c=sha256:$(printf 'c%.0s' {1..64})
devtools_b=sha256:$(printf 'b%.0s' {1..64})
migrate_d=sha256:$(printf 'd%.0s' {1..64})
account_e=sha256:$(printf 'e%.0s' {1..64})
commit_1=$(printf '1%.0s' {1..40})
commit_2=$(printf '2%.0s' {1..40})

# Publishes an image: the tag and the digest reference name the digest, and the digest reference carries the commit.
publish() {
  local repository=$1 tag=$2 digest=$3 commit=$4 entry
  entry=$temp/registry/$(tr '/:@' '___' <<< "$registry/$repository:$tag")
  printf '%s\n' "$digest" > "$entry"
  entry=$temp/registry/$(tr '/:@' '___' <<< "$registry/$repository@$digest")
  printf '%s\n' "$digest" > "$entry"
  printf '%s\n' "$commit" > "$entry.revision"
}

check_project() {
  local requested=$1 project=$2 settings
  : > "$STACK_TEST_CALLS"
  make -s sync_stack_up PROJECT="$requested"
  make -s sync_stack_down PROJECT="$requested"
  diff -u <(printf 'up %s\ndown %s\n' "$project" "$project") "$STACK_TEST_CALLS"
  settings=$(make -s sync_stack_env PROJECT="$requested")
  diff -u <(bash tests/server/stack.sh env "$requested") <(printf '%s\n' "$settings")
  eval "$settings"
  [[ $NUMEN_SYNC_TEST_ROOT_KEY == "key-of-http://127.0.0.1:18791/root-key" ]]
  [[ $NUMEN_SYNC_TEST_URL == http://127.0.0.1:18787 ]]
  [[ $NUMEN_SYNC_TEST_PAYMENT_URL == http://127.0.0.1:18789 ]]
  [[ $NUMEN_SYNC_TEST_BUCKET_URL == http://127.0.0.1:18790 ]]
  [[ $NUMEN_SYNC_TEST_STAND_URL == http://127.0.0.1:18791 ]]
  [[ -z ${NUMEN_ACCOUNT_TEST_URL:-} ]]
  settings=$(STACK_TEST_ACCOUNT_UP=1 bash tests/server/stack.sh env "$requested")
  eval "$settings"
  [[ $NUMEN_ACCOUNT_TEST_URL == http://127.0.0.1:18792 ]]
  unset NUMEN_ACCOUNT_TEST_URL
}

check_project numen-sync-other numen-sync-other
check_project "" numen-sync-test

# resolve pins numen-sync:main and the devtools and migration images of its commit, and a later :main does not move the stand.
publish numen-sync main "$server_a" "$commit_1"
publish numen-sync-devtools "sha-$commit_1" "$devtools_b" "$commit_1"
publish numen-migrate "sha-$commit_1" "$migrate_d" "$commit_1"
pins=$(env -u NUMEN_SYNC_IMAGE -u NUMEN_SYNC_DEVTOOLS_IMAGE -u NUMEN_MIGRATE_IMAGE bash tests/server/stack.sh resolve)
diff -u <(printf '%s\n' \
  "export NUMEN_SYNC_IMAGE=$registry/numen-sync@$server_a" \
  "export NUMEN_SYNC_DEVTOOLS_IMAGE=$registry/numen-sync-devtools@$devtools_b" \
  "export NUMEN_MIGRATE_IMAGE=$registry/numen-migrate@$migrate_d" \
  "export NUMEN_SYNC_SOURCE_SHA=$commit_1") <(printf '%s\n' "$pins")
publish numen-sync main "$server_c" "$commit_2"
(
  eval "$pins"
  : > "$STACK_TEST_IMAGES"
  bash tests/server/stack.sh fresh numen-sync-pinned > /dev/null 2>&1
  bash tests/server/stack.sh fresh numen-sync-pinned > /dev/null 2>&1
  images="$registry/numen-sync@$server_a $registry/numen-sync-devtools@$devtools_b $registry/numen-migrate@$migrate_d"
  diff -u <(for _ in 1 2; do
    printf '%s\n' "pull $images | --quiet sync keys payment stand migrate" \
      "ps $images | --all --format   container {{.Name}} ({{.Service}})" \
      "down $images | --volumes --remove-orphans" \
      "up $images | --detach --wait --quiet-pull"
  done) "$STACK_TEST_IMAGES"
)

# A server image named by a tag stays local, and the devtools and migration images beside it are pulled.
: > "$STACK_TEST_IMAGES"
NUMEN_SYNC_DEVTOOLS_IMAGE='' NUMEN_MIGRATE_IMAGE='' bash tests/server/stack.sh up numen-sync-local 2> /dev/null
diff -u <(printf '%s\n' "pull test   | --quiet keys payment stand migrate" "up test   | --detach --wait --quiet-pull") "$STACK_TEST_IMAGES"

# A devtools image of the server commit that is still missing fails after the tries, naming the commit.
publish numen-sync main "$server_a" "$commit_2"
: > "$STACK_TEST_INSPECTED"
if errors=$(env -u NUMEN_SYNC_IMAGE -u NUMEN_SYNC_DEVTOOLS_IMAGE -u NUMEN_MIGRATE_IMAGE NUMEN_SYNC_RESOLVE_TRIES=3 NUMEN_SYNC_RESOLVE_INTERVAL=0 \
  bash tests/server/stack.sh resolve 2>&1 > /dev/null); then
  echo "resolve passed without the devtools image of $commit_2" >&2
  exit 1
fi
[[ $errors == *"$commit_2"*"still missing after 3 tries"* ]]
[ "$(grep -c "numen-sync-devtools:sha-$commit_2" "$STACK_TEST_INSPECTED")" -eq 3 ]

# The migration image of the server commit is waited for as the devtools image is.
publish numen-sync-devtools "sha-$commit_2" "$devtools_b" "$commit_2"
: > "$STACK_TEST_INSPECTED"
if errors=$(env -u NUMEN_SYNC_IMAGE -u NUMEN_SYNC_DEVTOOLS_IMAGE -u NUMEN_MIGRATE_IMAGE NUMEN_SYNC_RESOLVE_TRIES=2 NUMEN_SYNC_RESOLVE_INTERVAL=0 \
  bash tests/server/stack.sh resolve 2>&1 > /dev/null); then
  echo "resolve passed without the migration image of $commit_2" >&2
  exit 1
fi
[[ $errors == *"numen-migrate:sha-$commit_2 is still missing after 2 tries"* ]]
[ "$(grep -c "numen-migrate:sha-$commit_2" "$STACK_TEST_INSPECTED")" -eq 2 ]

# Without an image of the account server the stack runs the sync server alone, and the payment webhooks go to the sync server.
: > "$STACK_TEST_ACCOUNT"
errors=$(bash tests/server/stack.sh up numen-sync-alone 2>&1 > /dev/null)
[[ $errors == *"no account server: $registry/numen-account:main cannot be read"* ]]
diff -u <(printf '%s\n' "up image= profiles= webhooks=") "$STACK_TEST_ACCOUNT"

# Once the registry has numen-account:main, up pulls it and runs the account server, which takes the payment webhooks.
publish numen-account main "$account_e" "$commit_2"
: > "$STACK_TEST_ACCOUNT"
: > "$STACK_TEST_IMAGES"
NUMEN_SYNC_IMAGE='' NUMEN_SYNC_DEVTOOLS_IMAGE='' NUMEN_MIGRATE_IMAGE='' bash tests/server/stack.sh up numen-sync-account 2> /dev/null
diff -u <(printf '%s\n' "pull    | --quiet" "up    | --detach --wait --quiet-pull") "$STACK_TEST_IMAGES"
diff -u <(printf '%s\n' "pull image= profiles=account webhooks=8792" "up image= profiles=account webhooks=8792") "$STACK_TEST_ACCOUNT"

# down removes the account server with the rest.
: > "$STACK_TEST_ACCOUNT"
bash tests/server/stack.sh down numen-sync-account
diff -u <(printf '%s\n' "down image= profiles=account webhooks=") "$STACK_TEST_ACCOUNT"

# resolve pins the account server of the server commit once the registry has numen-account:main.
publish numen-migrate "sha-$commit_2" "$migrate_d" "$commit_2"
publish numen-account "sha-$commit_2" "$account_e" "$commit_2"
pins=$(env -u NUMEN_SYNC_IMAGE -u NUMEN_SYNC_DEVTOOLS_IMAGE -u NUMEN_MIGRATE_IMAGE bash tests/server/stack.sh resolve)
diff -u <(printf '%s\n' \
  "export NUMEN_SYNC_IMAGE=$registry/numen-sync@$server_a" \
  "export NUMEN_SYNC_DEVTOOLS_IMAGE=$registry/numen-sync-devtools@$devtools_b" \
  "export NUMEN_MIGRATE_IMAGE=$registry/numen-migrate@$migrate_d" \
  "export NUMEN_ACCOUNT_IMAGE=$registry/numen-account@$account_e" \
  "export NUMEN_SYNC_SOURCE_SHA=$commit_2") <(printf '%s\n' "$pins")
(
  eval "$pins"
  : > "$STACK_TEST_ACCOUNT"
  bash tests/server/stack.sh up numen-sync-pinned-account 2> /dev/null
  diff -u <(printf '%s\n' "pull image=$registry/numen-account@$account_e profiles=account webhooks=8792" \
    "up image=$registry/numen-account@$account_e profiles=account webhooks=8792") "$STACK_TEST_ACCOUNT"
)
