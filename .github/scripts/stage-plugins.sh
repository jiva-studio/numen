#!/usr/bin/env bash
# Usage: stage-plugins.sh <plugins-dir> <destination>
# Copies manifest.json, README.md and whichever of bin, library, dist, themes, screenshots, locales and help exist
# from each plugin that has a manifest.json and one of bin, dist or themes into <destination>/<plugin>, and copies
# the plugin index plugins-index.json of <plugins-dir> into <destination>. Fails when <plugins-dir> has
# no index.
set -euo pipefail

plugins=$1
destination=$2

for p in "$plugins"/*; do
  if [[ -f $p/manifest.json && ( -d $p/bin || -d $p/dist || -d $p/themes ) ]]; then
    name=$(basename "$p")
    mkdir -p "$destination/$name"
    cp "$p/manifest.json" "$destination/$name/"
    if [[ -f $p/README.md ]]; then cp "$p/README.md" "$destination/$name/"; fi
    for folder in bin library dist themes screenshots locales help; do
      if [[ -d $p/$folder ]]; then cp -r "$p/$folder" "$destination/$name/"; fi
    done
  fi
done

if [[ ! -f $plugins/plugins-index.json ]]; then
  echo "::error::$plugins has no plugins-index.json: run make plugins_index"
  exit 1
fi
mkdir -p "$destination"
cp "$plugins/plugins-index.json" "$destination/"
