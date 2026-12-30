#!/usr/bin/env bash
# Builds the library for the targets named as Go names them, such as linux_amd64, into library/ of the plugin, with the
# license and a link to the source: a shared library for a computer, a static one for iOS and for Android, which needs
# ANDROID_NDK_HOME.
set -euo pipefail
cd "$(dirname "$0")"
if ! cat tinyasr.pin patches/*.patch | cmp -s - upstream/.fetched; then ./fetch-upstream.sh; fi

{ read -r repository; read -r commit; } < tinyasr.pin

for target in "$@"; do
	kind=cdylib
	case "$target" in
		android_arm64) triple=aarch64-linux-android kind=staticlib file=libnumen_speech.a ;;
		android_amd64) triple=x86_64-linux-android kind=staticlib file=libnumen_speech.a ;;
		ios_arm64) triple=aarch64-apple-ios kind=staticlib file=libnumen_speech.a ;;
		iossimulator_arm64) triple=aarch64-apple-ios-sim kind=staticlib file=libnumen_speech.a ;;
		linux_amd64) triple=x86_64-unknown-linux-gnu file=libnumen_speech.so ;;
		linux_arm64) triple=aarch64-unknown-linux-gnu file=libnumen_speech.so ;;
		darwin_amd64) triple=x86_64-apple-darwin file=libnumen_speech.dylib ;;
		darwin_arm64) triple=aarch64-apple-darwin file=libnumen_speech.dylib ;;
		windows_amd64) triple=x86_64-pc-windows-msvc file=numen_speech.dll ;;
		windows_arm64) triple=aarch64-pc-windows-msvc file=numen_speech.dll ;;
		*) echo "no such target: $target" >&2 && exit 1 ;;
	esac
	if [ "${target%_*}" = android ]; then
		bin=$(echo "$ANDROID_NDK_HOME"/toolchains/llvm/prebuilt/*/bin)
		linker=CARGO_TARGET_$(echo "$triple" | tr a-z- A-Z_)_LINKER
		export "$linker=$bin/${triple}24-clang"
	fi
	if command -v rustup > /dev/null; then rustup target add "$triple"; fi
	cargo rustc --locked --release --lib --target "$triple" --crate-type "$kind"
	mkdir -p "../library/$target"
	cp "target/$triple/release/$file" "../library/$target/$file"
	cp upstream/LICENSE "../library/$target/LICENSE.txt"
	cat > "../library/$target/SOURCE.txt" <<-TEXT
		$file is under the GNU General Public License, version 3, in LICENSE.txt. Its source:
		TinyASR: $repository/tree/$commit
		The wrapper and the patches: https://github.com/jiva-studio/numen/tree/$(git rev-parse HEAD)/plugins/engines-speech/native
	TEXT
done
