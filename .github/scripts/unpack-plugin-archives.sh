#!/usr/bin/env bash
# Usage: unpack-plugin-archives.sh <archives-dir> <plugins-src-dir> <destination> <platform> <arch>
# Unpacks verified plugin archives for one target platform into <destination>/<plugin>, combining
# arm64 and amd64 binaries with lipo and keeping the native libraries of both when <platform> is macos and <arch> is
# universal, and copies
# plugins-index.json from <plugins-src-dir>.
set -euo pipefail

archives=$1
plugins_src=$2
destination=$3
platform=$4
arch=$5

mkdir -p "$destination"

for p in "$plugins_src"/*; do
  if [[ ! -f $p/manifest.json ]]; then
    continue
  fi
  name=$(basename "$p")
  target_dir="$destination/$name"

  if [[ $platform == macos && $arch == universal ]]; then
    arm_archive="$archives/${name}-macos-arm64.tar.gz"
    amd_archive="$archives/${name}-macos-amd64.tar.gz"
    uni_archive="$archives/${name}-macos-universal.tar.gz"
    if [[ -f $arm_archive && -f $amd_archive ]]; then
      mkdir -p "$target_dir"
      tar -xzf "$arm_archive" -C "$target_dir"
      if [[ -f $target_dir/bin/$name ]]; then
        tmp_amd=$(mktemp -d)
        tar -xzf "$amd_archive" -C "$tmp_amd"
        mv "$target_dir/bin/$name" "$target_dir/bin/${name}-arm64"
        lipo -create "$target_dir/bin/${name}-arm64" "$tmp_amd/bin/$name" -output "$target_dir/bin/$name"
        if [[ -d $tmp_amd/library ]]; then cp -R "$tmp_amd/library" "$target_dir/"; fi
        rm -rf "$target_dir/bin/${name}-arm64" "$tmp_amd"
      fi
    elif [[ -f $uni_archive ]]; then
      mkdir -p "$target_dir"
      tar -xzf "$uni_archive" -C "$target_dir"
    fi
  else
    archive="$archives/${name}-${platform}-${arch}.tar.gz"
    uni_archive="$archives/${name}-${platform}-universal.tar.gz"
    if [[ -f $archive ]]; then
      mkdir -p "$target_dir"
      tar -xzf "$archive" -C "$target_dir"
    elif [[ -f $uni_archive ]]; then
      mkdir -p "$target_dir"
      tar -xzf "$uni_archive" -C "$target_dir"
    fi
  fi
done

if [[ -f $archives/plugins-index.json ]]; then
  cp "$archives/plugins-index.json" "$destination/"
elif [[ -f $plugins_src/plugins-index.json ]]; then
  cp "$plugins_src/plugins-index.json" "$destination/"
else
  echo "::error::plugins-index.json not found in $archives or $plugins_src"
  exit 1
fi
