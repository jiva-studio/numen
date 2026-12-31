# Numen Notes for the phone

A phone showing one of its vaults. The core is the one the window uses: `gomobile` binds it as an Android library and as an iOS framework, the application starts it on the loopback address, and the page calls it using the schema in `libs/shared/protocol`. A web view opens at most six connections to one port, so the page sends its streams to further loopback ports, which the core opens on request and serves with the handler and the token of the first one.

## What is here

- `core/` — the Go side: `Start(dir)` opens the vault the phone showed last and returns the port it serves on. `Stop()` closes it. The first vault is the folder `vault` under `dir`; every vault the person makes, empty or from a synced vault, is a folder in `vaults` under `dir`. The core opens another vault in place, through `VaultsService.OpenVault`, the way the computer does, and remembers it in `vaults.json`; the index `index.db` holds every vault apart.
- `ui/` — the npm package `@numen/mobile-notes`: the page, its build and `capacitor.config.ts`, which points Capacitor at `../android` and `../ios`. `npm run build` and `npx cap sync` run there.
- `cmd/dev/` — the phone core on a computer for `npm run dev`, built only with the tag `numen_debug`: a key file, the host name and a settings file stand in for what Android gives the core.
- `android/app/src/main/java/md/numen/notes/NumenCorePlugin.java` — the Capacitor plugin. It passes the core the folder the platform gave the application and passes the port to the page.
- `ios/App/` — the iOS project. `App/NumenCorePlugin.swift` is the same plugin for iOS, with one class per service of the platform, and `App/CoreHost.swift` holds the core. Xcode takes every file of `App`, `AppTests` and `AppUITests` from the folder, so a new Swift file needs no change of the project. `NumenNative` is the package of the bound core, the speech library and ONNX Runtime, `CapApp-SPM` the package of Capacitor and its plugins, which `cap sync ios` writes.
- `ui/src/core.ts` — the page's side: it reads the port, then creates a generated client.
- `ui/src/app/App.vue` — the vault the core opened, named at the top of the Notes tab, where the list of the vaults of the phone opens; the note it shows first, and three tabs: Notes, every note of the vault, listed again when the vault changes; Plex, the plex of the note opened last; Files, every file of the vault, where a large file is downloaded when it is opened and its download can be removed.
- `ui/scripts/shipPlugins.ts` — the plugin frontends the page package carries (`SHIPPED_PLUGINS` in `ui/vite.config.ts`). The build copies each built plugin to `plugin/<id>/` of the page, where `@numen/plugin-host` fetches it, and builds the host modules (`/sdk/*.js`) the plugin bundles import. A plugin is built before the page: `make interface` builds `libs/ui/components`, then `plugins/views-plex-graph` and `plugins/notes`, then the page.

## Building

The toolchain: a JDK 21, an Android SDK holding platform 36, build-tools 35 and an NDK, Rust with `rustup`, and `gomobile` on `PATH`. `make core` builds the speech library of `plugins/engines-speech` first.

```
export ANDROID_SDK_ROOT=…      # holds ndk/, platforms/android-36 and build-tools/35.0.0
export JAVA_HOME=…             # a JDK 21
make run                       # binds, builds, installs, opens
```

The iOS application needs a Mac with Xcode, Rust with `rustup`, and `gomobile` and `gobind` on `PATH`:

```
make ios_libraries             # builds the speech library and ONNX Runtime and binds the core
make ios_interface             # builds the page and copies it into the project
open ios/App/App.xcodeproj
```

`IOS_TARGETS=iossimulator/arm64` builds the libraries for the simulator alone. The tests of the scheme `App` run in the simulator with every server on a closed port. CI runs them in `.github/workflows/notes-ios.yml`. `notes-ios-testflight.yml` signs the app and uploads it to TestFlight (`docs/publishing.md`). A debug build reads the settings file that the environment variable `NUMEN_SETTINGS_FILE` names.

## Developing in a desktop browser

`npm run dev` in `ui/` starts the phone core on this computer (`go run -tags numen_debug ./cmd/dev` in this folder) and the page under Vite at `http://localhost:5173`, the one origin the core answers; open it in a desktop browser and debug with its developer tools. The core keeps the vault, the index and the keys in `numen/mobile-dev` of the user cache folder (`~/.cache` on Linux, `~/Library/Caches` on macOS; `NUMEN_DEV_DIR` sets another folder) and refuses to start without the settings file `numen.json` there (`NUMEN_DEV_SETTINGS` names another), so it never signs in at the production account server. Ctrl+C stops both; after a change to the Go code, start the command again. The screen lock always passes there, and shared or copied text goes to the clipboard. From the root of the repository:

```sh
eval "$(tests/server/stack.sh fresh numen-dev)"     # the local sync server and account server
export NUMEN_DEV_DIR=~/.cache/numen/mobile-dev && mkdir -p "$NUMEN_DEV_DIR"
jq -n --arg url "$NUMEN_SYNC_TEST_URL" --arg signIn "$NUMEN_ACCOUNT_TEST_URL" --arg root "$NUMEN_SYNC_TEST_ROOT_KEY" \
  '{v:1,"md.numen.sync":{server:$url,signInServer:$signIn,epochRootKey:$root,syncIntervalSeconds:1,removalDelaySeconds:1}}' \
  > "$NUMEN_DEV_DIR/numen.json"
(cd libs/ui/components && npm run build) && (cd libs/ui/workbench && npm run build) && (cd plugins/views-plex-graph && npm run build) && (cd plugins/notes && npm run build)
cd apps/mobile/notes/ui && npm run dev
```

A fresh start is deleting the folder. `npx vite` in `ui/` serves the page alone, for live reload on a device.

## What runs on a phone and what does not

The model of search by meaning runs on the phone with ONNX Runtime, which the application carries; the core is told its name in `core/libraries.go`. The model itself is downloaded when the person chooses it.

On Android it is `libonnxruntime.so` from `com.microsoft.onnxruntime:onnxruntime-android`. On iOS it is `onnxruntime.framework`, which `ios/onnxruntime/build.sh` links from the static library of the release that `ios/onnxruntime/onnxruntime.pin` names by version and SHA-256. ONNX Runtime is under the MIT license; the framework holds the license and the notices of its parts.

The test of search by meaning in the iOS project runs the model of `ios/App/Fixtures/EmbeddingModel`, which `create.py` there writes.

The whole of `libs/core/kernel` compiles for `android/arm64` with the NDK, OCR included. Nothing is cut for this build.

`modernc.org/libc` on `android/amd64` — an emulator or a Chromebook — calls `lstat`, `unlink`, `rename` and similar system calls, and Android's seccomp filter kills a process that does. On `arm64` the same library uses the `*at` forms. `make core` therefore binds the core against a copy of libc with the patch of `patches/modernc.org/libc@<version>` applied (`make libc`, in `build/android`); `make check_libc` runs `cmd/seccompcheck` against that copy under a filter that kills those calls, and CI runs it. Every other build takes libc as published.

## What the page may load

The policy is the `<meta http-equiv>` in `ui/index.html`, pinned by the check `ts/window-sources` (`tools/checks`), and `ui/src/app/App.policy.test.ts` runs what the page asks for. The window on the desktop is served its policy as a header; here the package serves the page and sets none, so the page contains its own. This means `frame-ancestors` is not available, because a page cannot set it for itself. It also means the bridge that Capacitor injects (an inline script inserted directly after `<head>`) runs before the policy is parsed, so the policy does not apply to it.

Three things are still to be checked on a device: that the style attributes the components set at runtime are drawn under `style-src 'unsafe-inline'`; that on a WebView too old for a message listener the bridge's reply, evaluated into the page from the native side, is not read as a script the policy refuses; and that every part of the application is shown.

## Sync on the phone

The phone syncs through the cloud only, with the same protocol and the same `numen-sync` code as the computers, while the application is on the screen. When it leaves the screen it sends what the person wrote within 20 seconds and then stops; when it returns it runs one pass at once and opens the stream again. On Android 12 and later one expedited job per leave keeps the application awake until that last pass ends. There is no foreground service, no periodic job and no push channel.

A file of a synced vault that is not a note and not an image of 5 MiB or less is listed with the text "Not downloaded" and is downloaded when the person opens it. Removing a download frees the space and keeps the file in the vault.

A device joins the identity of the phone, or the phone joins the identity of another device, by a QR code, with the link calls of `IdentityService` the computer makes; the plugin Numen Account carries the link through the account server. "Link a new device" shows the code of the phone; "Use existing" reads the code of another device with the camera, through `getUserMedia` of the WebView and the scanner of `@numen/ui`. Capacitor's `BridgeWebChromeClient` asks Android for the permission `CAMERA` when the page asks for the camera, and grants the page the camera once the person allowed it.

### Checks

`ui/scripts/device-check.sh` runs on mridanga against the arm64 emulator `numen-arm64` and is not part of CI. It builds the debug application and a computer (`numen-notes-debug`), starts the local sync server of `tests/server`, seeds a new account, syncs the vault `Test` from the computer to the phone and runs the scenarios of `features/mobile/sync` in one sequence.

#### Running the device check on mridanga

Prerequisites:

- the AVD `numen-arm64`, and no emulator running: the check starts its own and stops only that one; when the AVD has a screen lock, the check waits after the boot until the lock is passed (`adb shell input keyevent 82`, then `adb shell input text <PIN>` and `adb shell input keyevent 66`), and the lock returns whenever SystemUI restarts;
- `ANDROID_HOME` and `ANDROID_SDK_ROOT` set to `~/Library/Android/sdk`, with its `platform-tools` and `emulator` on `PATH`;
- `ANDROID_NDK_HOME=~/Library/Android/sdk/ndk/27.2.12479018` and JDK 21 as `JAVA_HOME`;
- `gomobile` in `~/go/bin` and `cargo`, on `PATH`;
- colima running, with the images `ghcr.io/jiva-studio/numen-sync:main`, `ghcr.io/jiva-studio/numen-sync-devtools:main` and `ghcr.io/jiva-studio/numen-migrate:main` present locally;
- `npm ci --ignore-scripts` run at the root of the repository.

The command, from the root of the repository:

```sh
NUMEN_SYNC_IMAGE=ghcr.io/jiva-studio/numen-sync:main \
NUMEN_SYNC_DEVTOOLS_IMAGE=ghcr.io/jiva-studio/numen-sync-devtools:main \
NUMEN_MIGRATE_IMAGE=ghcr.io/jiva-studio/numen-migrate:main \
nix shell nixpkgs#nodejs_22 nixpkgs#go nixpkgs#jq --command caffeinate -i apps/mobile/notes/ui/scripts/device-check.sh
```

`SKIP_BUILD=1` reuses the debug application, `numen-notes-debug` and `syncaccount` of the previous run.

The phone reaches the server through `adb reverse` of the server and bucket ports, so its server address is `http://127.0.0.1:18700`, the address the server names itself by. The core keeps its settings in `files/numen.json` of the application in every build, and Numen Sync records there whether it keeps running. The check writes the server address into that file with `adb shell run-as` before the first start, which only a debug build allows; in a release build only the application writes the file, so it uses the default server.

Covered: a note written while Numen is closed arrives when it opens; a note arrives while Numen is open; a large file is listed and not downloaded; an opened file is downloaded; the phone still lists a file after its download is removed; a file downloads again; a file is not downloaded while the server is away; a moved file is listed in its new place; a deleted file leaves the list; Numen asks for nothing when it leaves the screen; Numen asks again when it comes back; a note is sent when Numen leaves the screen; a note written without the network is sent later.

Later: the vault keeps a file after its download is removed (needs a call of the test server that reads a file of a vault); a file that was not downloaded is moved on the phone and a file deleted on the phone leaves the vault (the phone has no move and no delete).

On a failure the check names the step that failed. With `KEEP_WORK=1` it keeps its work folder and prints its path; the log of the computer is `computer.log` there.
The list below is run by hand on a real device before the release. Each line says what to do and what must happen.

1. The key vault survives a restart and a device lock: connect, force-stop the application, lock the device, open the application. The identity is still there and no recovery words are asked.
2. Doze and App Standby: leave the application for 30 minutes, open it. One pass runs and the tree is current.
3. Battery: leave the application in the pocket for an hour. The Battery usage screen shows no background use by the application.
4. Mobile data and Wi-Fi: open a file of 100 MB on mobile data, switch on airplane mode in the middle, switch it off, open the file again. The download resumes where it stopped and the file opens.
5. Rotation does not leave the screen: rotate while a download runs. The download goes on and the stream stays open.
6. Low storage: fill the device, open a file larger than the room left. The phone warns and no part of the file is in the vault.
7. Camera link (#2575): scan the code of a computer. The phone shows the synced vault.

The iOS list is this list.
