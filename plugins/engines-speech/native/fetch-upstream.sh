#!/usr/bin/env bash
# Puts the pinned TinyASR sources, without the models, into upstream/ and applies patches/ to them.
set -euo pipefail
cd "$(dirname "$0")"
{ read -r repository; read -r commit; } < tinyasr.pin
rm -rf upstream
git init -q upstream
git -C upstream config core.autocrlf false
# From the input, since the shell of Git for Windows rewrites an argument that begins with a slash.
printf '%s\n' /src/ /tests/ /include/ /Cargo.toml /README.md /LICENSE | git -C upstream sparse-checkout set --no-cone --stdin
git -C upstream fetch -q --depth 1 --filter=blob:none "$repository" "$commit"
git -C upstream -c advice.detachedHead=false checkout -q FETCH_HEAD
for patch in patches/*.patch; do
	git -C upstream apply --whitespace=nowarn "../$patch"
done
cat tinyasr.pin patches/*.patch > upstream/.fetched
