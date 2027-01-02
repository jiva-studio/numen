#!/usr/bin/env bash
# Runs check-staged-plugins.sh on an empty directory, a matching pair, a non-matching pair and pairs
# that differ by the README.md, the screenshots or the help of a plugin, and pairs whose staged plugin is private.
set -euo pipefail

check="$(dirname "$0")/check-staged-plugins.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

make_plugin() {
  mkdir -p "$1/$2"
  echo '{}' > "$1/$2/manifest.json"
}

expect() {
  local want=$1 name=$2
  shift 2
  if "$check" "$@" >/dev/null 2>&1; then got=0; else got=1; fi
  if [[ $got != "$want" ]]; then
    echo "FAIL: $name (exit $got, want $want)"
    exit 1
  fi
  echo "ok: $name"
}

mkdir -p "$work/empty-plugins" "$work/empty-staged"
expect 1 "no plugin has a manifest" "$work/empty-plugins" "$work/empty-staged"

make_plugin "$work/plugins" alpha
make_plugin "$work/plugins" beta
make_plugin "$work/same" alpha
make_plugin "$work/same" beta
expect 0 "staged plugins match" "$work/plugins" "$work/same"

make_plugin "$work/short" alpha
expect 1 "a plugin is not staged" "$work/plugins" "$work/short"

mkdir -p "$work/none"
expect 1 "nothing is staged" "$work/plugins" "$work/none"

make_documented_plugin() {
  make_plugin "$1" alpha
  echo '# Alpha' > "$1/alpha/README.md"
  mkdir -p "$1/alpha/screenshots"
  echo 'picture' > "$1/alpha/screenshots/main-light.webp"
  mkdir -p "$1/alpha/help"
  echo '# Alpha' > "$1/alpha/help/alpha.md"
}

make_documented_plugin "$work/documented"
make_documented_plugin "$work/documented-staged"
expect 0 "README.md, screenshots and help are staged" "$work/documented" "$work/documented-staged"

make_plugin "$work/no-readme" alpha
mkdir -p "$work/no-readme/alpha/screenshots"
expect 1 "README.md is not staged" "$work/documented" "$work/no-readme"

make_plugin "$work/no-screenshots" alpha
echo '# Alpha' > "$work/no-screenshots/alpha/README.md"
expect 1 "screenshots are not staged" "$work/documented" "$work/no-screenshots"

make_documented_plugin "$work/no-help"
rm -r "$work/no-help/alpha/help"
expect 1 "help is not staged" "$work/documented" "$work/no-help"

make_plugin "$work/private" alpha
make_plugin "$work/private" beta
chmod 700 "$work/private/alpha"
expect 1 "a staged plugin folder is private" "$work/plugins" "$work/private"
chmod 755 "$work/private/alpha"
chmod 600 "$work/private/beta/manifest.json"
expect 1 "a staged plugin file is private" "$work/plugins" "$work/private"
