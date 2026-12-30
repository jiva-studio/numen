#!/usr/bin/env bash
# Builds onnxruntime.xcframework, for a device and for the simulator of an Apple silicon Mac, at the path given.
# Microsoft publishes ONNX Runtime for iOS as a static library, and the core opens a dynamic one, so the pinned release
# is linked into a dynamic framework, with the license and the privacy manifest in it and the symbols in a dSYM beside it.
# IPHONEOS_DEPLOYMENT_TARGET is the minimum iOS of the framework.
set -euo pipefail
output=$1
{ read -r version; read -r checksum; } < "$(dirname "$0")/onnxruntime.pin"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
curl -fsSL --retry 3 -o "$work/release.zip" \
	"https://api.nuget.org/v3-flatcontainer/microsoft.ml.onnxruntime/$version/microsoft.ml.onnxruntime.$version.nupkg"
echo "$checksum  $work/release.zip" | shasum -a 256 -c -
unzip -q "$work/release.zip" runtimes/ios/native/onnxruntime.xcframework.zip LICENSE ThirdPartyNotices.txt -d "$work"
unzip -q "$work/runtimes/ios/native/onnxruntime.xcframework.zip" -d "$work"

frameworks=()
link_framework() {
	local sdk=$1 slice=$2 triple=$3
	local static="$work/onnxruntime.xcframework/$slice/onnxruntime.framework"
	local framework="$work/$sdk/onnxruntime.framework"
	mkdir -p "$framework"
	xcrun --sdk "$sdk" clang++ -dynamiclib -target "$triple" -Wl,-force_load,"$static/onnxruntime" \
		-framework Foundation -weak_framework CoreML -Wl,-dead_strip \
		-Wl,-exported_symbol,_OrtGetApiBase -Wl,-exported_symbol,_OrtSessionOptionsAppendExecutionProvider_CoreML \
		-install_name @rpath/onnxruntime.framework/onnxruntime -o "$framework/onnxruntime"
	xcrun dsymutil "$framework/onnxruntime" -o "$framework.dSYM"
	xcrun strip -x "$framework/onnxruntime"
	cp "$static/Info.plist" "$work/LICENSE" "$work/ThirdPartyNotices.txt" "$(dirname "$0")/PrivacyInfo.xcprivacy" "$framework/"
	# App Store Connect refuses a framework whose minimum iOS is not the one its binary was linked for.
	plutil -replace MinimumOSVersion -string "$IPHONEOS_DEPLOYMENT_TARGET" "$framework/Info.plist"
	frameworks+=(-framework "$framework" -debug-symbols "$framework.dSYM")
}
link_framework iphoneos ios-arm64 "arm64-apple-ios$IPHONEOS_DEPLOYMENT_TARGET"
link_framework iphonesimulator ios-arm64_x86_64-simulator "arm64-apple-ios$IPHONEOS_DEPLOYMENT_TARGET-simulator"

rm -rf "$output"
xcodebuild -create-xcframework "${frameworks[@]}" -output "$output"
