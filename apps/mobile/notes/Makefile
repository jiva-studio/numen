# The phone: the core bound as a library, and a page that asks it.
#
# ANDROID_SDK_ROOT must name an SDK holding an NDK and build-tools 35.
# JAVA_HOME must name a JDK 21.

ANDROID_NDK_HOME ?= $(ANDROID_SDK_ROOT)/ndk/28.2.13676358
GOMOBILE ?= $(shell go env GOPATH)/bin/gomobile

# The architectures a phone and an emulator run.
TARGETS ?= android/arm64,android/amd64

comma := ,

# The core is bound against this API level, and variables.gradle says the same.
API ?= 24

ROOT := $(abspath ../../..)

# The Android build takes modernc.org/libc with the patches of patches/ applied, through a workspace of its own.
LIBC_VERSION = $(shell go list -m -f '{{.Version}}' modernc.org/libc)
LIBC_PATCHES = $(ROOT)/patches/modernc.org/libc@$(LIBC_VERSION)

.PHONY: core speech libc check_libc interface apk install run clean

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

## interface builds the libraries the page imports, the plugin frontends it carries, then the page, and copies it into
## the Android project.
interface:
	cd ../../../libs/ui/components && npm run build
	cd ../../../libs/ui/mobile && npm run build
	cd ../../../plugins/views-plex-graph && npm run build
	cd ../../../plugins/notes && npm run build
	cd ../../../plugins/tools-taxonomy && npm run build
	cd ../../../plugins/tools-history && npm run build
	cd ui && npm run build && npx cap sync android

## apk builds the debug application.
apk: core interface
	cd android && ./gradlew assembleDebug

## install puts it on whatever adb is talking to.
install: apk
	adb install -r android/app/build/outputs/apk/debug/app-debug.apk

## run installs it and opens it.
run: install
	adb shell am start -n md.numen.notes/.MainActivity

clean:
	rm -rf build ui/dist android/app/libs/numen.aar android/app/libs/numen-sources.jar
	cd android && ./gradlew clean
