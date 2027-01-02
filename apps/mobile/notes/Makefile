# The phone: the core bound as a library, and a page that asks it.
#
# ANDROID_SDK_ROOT must name an SDK holding an NDK and build-tools 35.
# JAVA_HOME must name a JDK 21.
#
# The ios_ targets run on a Mac with Xcode.

ANDROID_NDK_HOME ?= $(ANDROID_SDK_ROOT)/ndk/28.2.13676358
GOMOBILE ?= $(shell go env GOPATH)/bin/gomobile

# The architectures a phone and an emulator run.
TARGETS ?= android/arm64,android/amd64

# The architectures an iPhone and the simulator of an Apple silicon Mac run.
IOS_TARGETS ?= ios/arm64,iossimulator/arm64

# The oldest iOS the core runs on, and App.xcodeproj says the same.
IOS_VERSION := 18.0

comma := ,

IOS_SPEECH_TARGETS = $(subst /,_,$(subst $(comma), ,$(IOS_TARGETS)))

# The core is bound against this API level, and variables.gradle says the same.
API ?= 24

ROOT := $(abspath ../../..)

# The Android build takes modernc.org/libc with the patches of patches/ applied, through a workspace of its own.
LIBC_VERSION = $(shell go list -m -f '{{.Version}}' modernc.org/libc)
LIBC_PATCHES = $(ROOT)/patches/modernc.org/libc@$(LIBC_VERSION)

.PHONY: core speech libc check_libc libraries page interface apk install run ios_libraries ios_core ios_speech ios_onnxruntime ios_interface clean

## core binds the Go core as an Android library.
# gomobile runs in build/android so that it finds the workspace there; GOWORK would also reach the build of the module
# gomobile generates, which is outside the workspace and fails.
core: libc speech
	mkdir -p android/app/libs
	cd build/android && ANDROID_NDK_HOME=$(ANDROID_NDK_HOME) $(GOMOBILE) bind \
		-target=$(TARGETS) -androidapi $(API) -tags numen_speech_static -ldflags="-s -w" \
		-o $(CURDIR)/android/app/libs/numen.aar $(CURDIR)/core

## speech builds the native library of plugins/engines-speech for each architecture, which the core links in.
speech:
	ANDROID_NDK_HOME=$(ANDROID_NDK_HOME) $(ROOT)/plugins/engines-speech/native/build.sh $(foreach target,$(subst $(comma), ,$(TARGETS)),$(subst /,_,$(target)))

## libc copies the modernc.org/libc the module graph selects into build/android, applies its patches, and writes
## build/android/go.work: the workspace of the repository with libc replaced by that copy.
libc:
	@test -d $(LIBC_PATCHES) || { echo "patches/ has no folder for modernc.org/libc $(LIBC_VERSION): port the patch of the previous version (patches/README.md)" >&2; exit 1; }
	rm -rf build/android
	mkdir -p build/android
	go mod download modernc.org/libc
	cp -R "$$(go list -m -f '{{.Dir}}' modernc.org/libc)" build/android/libc
	chmod -R u+w build/android/libc
	for p in $(LIBC_PATCHES)/*.patch; do patch -d build/android/libc -p1 -N -F0 -i "$$p" || exit 1; done
	sed -E 's#(^[[:space:]]+|=> )\./#\1$(ROOT)/#' $(ROOT)/go.work > build/android/go.work
	go work edit -replace=modernc.org/libc=./libc build/android/go.work

## check_libc runs cmd/seccompcheck, built against the patched libc, on linux/amd64.
check_libc: libc
	GOWORK=$(CURDIR)/build/android/go.work go run ./cmd/seccompcheck

## page builds the plugin frontends the page carries, then the page.
page:
	cd ../../../plugins/views-plex-graph && npm run build
	cd ../../../plugins/notes && npm run build
	cd ../../../plugins/editor-tables && npm run build
	cd ../../../plugins/editor-images && npm run build
	cd ../../../plugins/editor-mermaid && npm run build
	cd ../../../plugins/editor-math && npm run build
	cd ../../../plugins/editor-callouts && npm run build
	cd ../../../plugins/editor-embeds && npm run build
	cd ../../../plugins/editor-web-embeds && npm run build
	cd ../../../plugins/tools-taxonomy && npm run build
	cd ../../../plugins/tools-history && npm run build
	cd ui && npm run build

## libraries builds the libraries the page and the plugin frontends import.
libraries:
	cd ../../../libs/ui/components && npm run build
	cd ../../../libs/ui/mobile && npm run build

## interface builds the page and what it imports, and copies it into the Android project.
interface: libraries page
	cd ui && npx cap sync android

## apk builds the debug application.
apk: core interface
	cd android && ./gradlew assembleDebug

## install puts it on whatever adb is talking to.
install: apk
	adb install -r android/app/build/outputs/apk/debug/app-debug.apk

## run installs it and opens it.
run: install
	adb shell am start -n md.numen.notes/.MainActivity

## ios_libraries builds the libraries the iOS project links.
ios_libraries: ios_speech ios_onnxruntime ios_core

## ios_core binds the Go core as a framework for the iOS project. iOS has no FSEvents, so the core watches its files with
## kqueue.
ios_core:
	$(GOMOBILE) bind -target=$(IOS_TARGETS) -iosversion $(IOS_VERSION) -tags "numen_speech_static kqueue" \
		-trimpath -ldflags="-s -w" -o ios/App/NumenNative/Numen.xcframework $(CURDIR)/core

## ios_speech builds the native library of plugins/engines-speech for each iOS architecture, which the app links.
ios_speech:
	IPHONEOS_DEPLOYMENT_TARGET=$(IOS_VERSION) $(ROOT)/plugins/engines-speech/native/build.sh $(IOS_SPEECH_TARGETS)
	rm -rf ios/App/NumenNative/NumenSpeech.xcframework
	xcodebuild -create-xcframework -output ios/App/NumenNative/NumenSpeech.xcframework \
		$(foreach target,$(IOS_SPEECH_TARGETS),-library $(ROOT)/plugins/engines-speech/library/$(target)/libnumen_speech.a)

## ios_onnxruntime builds the framework of ONNX Runtime the app carries, for a device and for the simulator.
ios_onnxruntime:
	IPHONEOS_DEPLOYMENT_TARGET=$(IOS_VERSION) ios/onnxruntime/build.sh ios/App/NumenNative/onnxruntime.xcframework

## ios_interface builds the page and what it imports, and copies it into the iOS project.
ios_interface: libraries page
	cd ui && npx cap sync ios

clean:
	rm -rf build ui/dist ios/App/NumenNative/*.xcframework ios/App/App/public android/app/libs/numen.aar android/app/libs/numen-sources.jar
	cd android && ./gradlew clean
