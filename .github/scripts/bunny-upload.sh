#!/usr/bin/env bash
# Puts every file of a folder into Bunny Storage under a path, latest.json last,
# so a feed never names a file that is not up yet.
#
#   bunny-upload.sh <folder> <path>
#
# ENDPOINT, ZONE and KEY come from the environment. The key is passed in a
# file: a command line is read by anything on the machine and is what an
# error prints.
set -euo pipefail

from=$1
under=$2

umask 077
header=$(mktemp)
trap 'rm -f "$header"' EXIT
printf 'AccessKey: %s\n' "$KEY" > "$header"

put() {
  local name=$1 sum code
  # Storage refuses a file whose bytes do not match the checksum it is given.
  sum=$(sha256sum "$from/$name" | cut -d' ' -f1)
  code=$(curl -sS -o /dev/null -w '%{http_code}' --retry 3 \
    -T "$from/$name" "https://$ENDPOINT/$ZONE/$under/$name" \
    -H @"$header" \
    -H 'Content-Type: application/octet-stream' \
    -H "Checksum: ${sum^^}")
  echo "$code  $under/$name"
  case "$code" in
    20*) ;;
    *) echo "::error::$under/$name was refused with $code"; exit 1 ;;
  esac
}

mapfile -t names < <(find "$from" -maxdepth 1 -type f ! -name latest.json -printf '%f\n' | sort)
for name in "${names[@]}"; do
  put "$name"
done
if [ -f "$from/latest.json" ]; then
  put latest.json
fi
