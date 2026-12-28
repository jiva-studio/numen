#!/usr/bin/env bash
# Tests the library build.sh made for this machine, and the Go binding over it, with the real models.
set -euo pipefail
cd "$(dirname "$0")"
./fetch-models.sh
cargo test --release --locked -- --include-ignored
cargo rustc --release --locked --lib --crate-type cdylib --features test-panic --target-dir target/panic

folder="$PWD/target/panic/release"
case "$(uname -s)" in
	MINGW* | MSYS*) library=$(cygpath -w "$folder/numen_speech.dll") ;;
	Darwin) library="$folder/libnumen_speech.dylib" ;;
	*) library="$folder/libnumen_speech.so" ;;
esac
cd ..
NUMEN_SPEECH_NATIVE_REQUIRED=1 NUMEN_SPEECH_PANIC_LIBRARY="$library" \
	go test ./backend/internal/adapter/tinyasr/... ./backend/service/...
