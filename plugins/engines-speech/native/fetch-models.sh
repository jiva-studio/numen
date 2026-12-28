#!/usr/bin/env bash
# Puts the models the tests read into models/, unpacked.
set -euo pipefail
cd "$(dirname "$0")"
{ read -r repository; read -r commit; } < tinyasr.pin
mkdir -p models
for name in en-ru-uk.tzf silero_vad.onnx; do
	[ -s "models/$name" ] || curl -fsSL --retry 3 "https://raw.githubusercontent.com/${repository#https://github.com/}/$commit/models/$name.gz" | gunzip > "models/$name"
done
