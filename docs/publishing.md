# Publishing

Where the page, the manual, the release feeds and the builds are served from, and what has to exist for the workflows to put them there.

## Three stores

Storage on bunny.net is never readable from the web: reading it needs the zone's password, and the password is a secret. What serves a file to the world is a **pull zone** placed in front of a storage zone. So a store is public exactly to the extent that a pull zone points at it, and each of the three has its own store — nothing in one store can be read through another store's pull zone.

|                                     | Storage zone | Pull zone    | Served from                                 |
| ----------------------------------- | ------------ | ------------ | ------------------------------------------- |
| The page                            | `numen-site` | `numen-site` | `numen-site.b-cdn.net`, and `numen.md`      |
| The manual                          | `numen-docs` | `numen-docs` | `numen-docs.b-cdn.net`, and `docs.numen.md` |
| The builds, the feeds, the registry | `numen`      | `numen-dl`   | `numen-dl.b-cdn.net`, and `dl.numen.md`     |

Every store is in Falkenstein, so the endpoint is `storage.bunnycdn.com`. Each zone serves from every continent and caches files for thirty days.

The page and the manual go into the root of their stores. The builds and the release feeds go into `releases/` of the `numen` store, the plugin registry and the quality data into `plugins/`. `robots.txt` at its root, published by `downloads-robots.yml` from `.github/downloads/robots.txt`, keeps crawlers out of `releases/`.

The manual is a folder of folders, each holding an `index.html`, and a pull zone in front of storage returns the file inside for `/install/` and `/install` alike. Nothing has to be configured for that.

## What is in a release

| Where                              | What is in it                                                                                    |
| ---------------------------------- | ------------------------------------------------------------------------------------------------ |
| `dl.numen.md/releases/latest/`     | The newest stable release under names without a version, its feed `latest.json`, and its recipes |
| `dl.numen.md/releases/nightly/`    | The same for the newest nightly                                                                  |
| `dl.numen.md/releases/v<version>/` | The builds of that version under names that carry its label, its recipes and its `checksums.txt` |
| The GitHub release `v<version>`    | The notes, the `checksums.txt` of the version with its signatures, and a link to each file       |

Fourteen builds and the files that go with them, on the shelf of each channel (`releases/latest/` and `releases/nightly/`):

| File                               | What it is                                                                        |
| ---------------------------------- | --------------------------------------------------------------------------------- |
| `numen-macos.dmg`                  | The window, universal, signed and notarized                                       |
| `numen-windows-setup.exe`          | The installer, with the webview bootstrapper                                      |
| `numen-windows-amd64.zip`          | The window on its own                                                             |
| `numen-linux-amd64.deb`            | Debian and Ubuntu                                                                 |
| `numen-linux-arm64.deb`            | The same package for arm64                                                        |
| `numen-linux-amd64.rpm`            | Fedora and RHEL                                                                   |
| `numen-linux-arm64.rpm`            | The same package for arm64                                                        |
| `numen-linux-amd64.flatpak`        | Any distribution with flatpak installed; the browser comes from the GNOME runtime |
| `numen-linux-arm64.flatpak`        | The same flatpak for arm64                                                        |
| `numen-linux-amd64.snap`           | Ubuntu; the browser is bundled inside                                             |
| `numen-linux-arm64.snap`           | The same snap for arm64                                                           |
| `numen-linux-amd64.AppImage`       | Any distribution, nothing installed; WebKit and GTK are bundled inside            |
| `numen-linux-arm64.AppImage`       | The same AppImage for arm64                                                       |
| `numen-linux-amd64.AppImage.zsync` | The block checksums AppImageUpdate fetches to update the amd64 AppImage           |
| `numen-linux-arm64.AppImage.zsync` | The same for the arm64 AppImage                                                   |
| `numen-linux-amd64.tar.gz`         | The two windows, the `numen` command line and the icons a desktop shows for them  |
| `PKGBUILD`                         | The recipe an Arch machine uses to build a package from the archive               |
| `numen-nix.tar.gz`                 | The flake a Nix machine reads; it refers to the archive above                     |
| `checksums.txt`                    | The SHA-256 of each build                                                         |
| `latest.json`                      | The feed of the channel                                                           |

Each file also has a Cosign signature (`.sigstore.json`) and attestation (`.intoto.jsonl`) beside it, under each of its names. The folder of a version holds the same builds under names that carry its label, the two recipes and a `checksums.txt` of its own names, each signed the same way. The GitHub release of the version holds its notes, that `checksums.txt` with its signature and attestation, and a link to each file in the folder of the version.

The `PKGBUILD` and the flake are recipes: they are read rather than fetched by a machine, so they are stored under their own names and are not in the manifest. Each is written by the run that made the build it refers to, and contains the address of the labelled archive in the folder of its version and its hash.

Each AppImage carries its update information, `zsync|https://dl.numen.md/releases/latest/numen-linux-<arch>.AppImage.zsync` in a stable build and `releases/nightly/` in place of `releases/latest/` in a nightly, so AppImageUpdate follows the shelf of the channel the build came from. Its zsync file points to the AppImage beside it on the same shelf, so it is stored on the shelf only and is not in the manifest. The desktop entry inside the image carries `X-AppImage-Name`, `X-AppImage-Version`, `X-AppImage-Arch` and `X-AppImage-Homepage`, and a stable build also `X-AppImage-UpdateURL`; AppManager reads a GitHub address there as the stable channel, so a nightly has none.

The flake is distributed as a file — `nix run tarball+https://dl.numen.md/releases/latest/numen-nix.tar.gz` is what a user runs. It holds `flake.nix`, `tools/build-nix/numen.nix`, the desktop entries and the icons, a `tools/build-nix/release.json` written by the run, and the lock: a flake downloaded as a file cannot create its own lock file.

What an Arch user installs is the AUR package `numen-bin`. Pushing the `PKGBUILD` to the AUR is done manually by a person; the AUR repository contains this file and nothing else from this project.

Each build is stored twice: on the shelf of its channel under a name without a version, so that `https://dl.numen.md/releases/latest/<name>` — what the page is written with — always leads to the newest stable release, and in the folder of its version under a name that carries its label. The label of a stable release is its version, `numen-2026.9.0-macos.dmg`; the label of a nightly is its stamp, `numen-2026.9.1-nightly.884-884-283d1d5-macos.dmg`.

`latest.json` records the version, the build number, the commit, the stamp, the channel, the address of the GitHub release page, when it was released, and for each build its name without a version, platform, architecture, kind, size, SHA-256, and the address of its labelled file in the folder of its version. A machine checking for the newest version fetches that address, and the page points its links to it, so a file taken from the page shows in its own name which build it is.

A feed lists the builds its run made: a platform that was not built in a run is not in the feed, and the page hides its rows.

## What a number means

A release is named by a git tag, `v0.4.0-alpha.1`, and that tag is the only place the version is recorded. The build number is the count of commits up to the one that was built; it rises with every commit and never repeats. The third part is the commit itself, seven characters of it, which identifies the source and nothing else.

The three written with dashes between them are the stamp, `0.4.0-alpha.1-364-283d1d5`, and every file of a nightly in the folder of its version contains it in its name; a file of a stable release contains the version alone.

| Where                              | What it contains                                                                       |
| ---------------------------------- | -------------------------------------------------------------------------------------- |
| The file names of a nightly        | The version, the build number and the commit                                           |
| `numen-notes --version`            | `numen-notes 0.4.0-alpha.1 (build 364, commit 283d1d5)`                                |
| The corner of the welcome screen   | The version                                                                            |
| macOS `CFBundleShortVersionString` | The version                                                                            |
| macOS `CFBundleVersion`            | The build number, which macOS uses to order two builds of one version                  |
| Windows `VIProductVersion`         | `0.4.0.364` — four numbers, the last of them the build                                 |
| The MSIX package                   | `0.4.0.0` — the first three numbers of the version and 0; the Store keeps the fourth   |
| The deb and the rpm                | `0.4.0~alpha.1`, because both package managers sort a tilde version before the release |
| The snap                           | The version as it is written                                                           |
| The `PKGBUILD`                     | `0.4.0_alpha.1`, a pkgver without a dash                                               |
| `latest.json`                      | The version, the build number, the commit and the stamp, as four fields                |

The version, the build number and the commit are set in the binary at link time, and the linker silently ignores a variable name it does not find, so the Linux job runs the binary it just built to print its version and stops if the output does not contain all three. The version is set in the page as `VITE_NUMEN_VERSION` while the page is built, and the welcome screen reads it from there.

## What the workflows are given

Variables:

| Variable                  | Value                   |
| ------------------------- | ----------------------- |
| `BUNNY_STORAGE_ENDPOINT`  | `storage.bunnycdn.com`  |
| `BUNNY_STORAGE_ZONE`      | `numen`                 |
| `BUNNY_SERVED_FROM`       | `https://dl.numen.md`   |
| `BUNNY_SITE_STORAGE_ZONE` | `numen-site`            |
| `BUNNY_SITE_PULL_ZONE_ID` | `6406733`               |
| `BUNNY_SITE_SERVED_FROM`  | `https://numen.md`      |
| `BUNNY_DOCS_STORAGE_ZONE` | `numen-docs`            |
| `BUNNY_DOCS_PULL_ZONE_ID` | `6415145`               |
| `BUNNY_DOCS_SERVED_FROM`  | `https://docs.numen.md` |

Three more variables are the identity Partner Center gives the Microsoft Store package: `MSSTORE_IDENTITY_NAME` (Package/Identity/Name), `MSSTORE_PUBLISHER` (Package/Identity/Publisher, `CN=...`) and `MSSTORE_PUBLISHER_DISPLAY_NAME`. Until they are set the package carries the placeholder identity `Numen.Placeholder`, `CN=Numen Placeholder`.

Secrets: `BUNNY_STORAGE_KEY`, `BUNNY_SITE_STORAGE_KEY` and `BUNNY_DOCS_STORAGE_KEY` are the three stores' own passwords; `BUNNY_API_KEY` is the account key, which purging requires. They are stored in 1Password next to the account key they came from. Every job that writes to or deletes from the `numen` store runs in the `production` environment, so `BUNNY_STORAGE_KEY` belongs to that environment and not to the repository.

Each workflow checks every one of these before it does anything, so a missing one is reported by name before downstream operations fail.

## How the workflows run

**The page.** `site.yml` builds it on every pull request. On the default branch it also uploads what was built, deletes anything in the store that this build did not write, purges the edge, and then fetches the page over the public address to check that an anonymous visitor can read it.

**The manual.** `docs.yml` does the same for `apps/docs`, and checks one thing more before it builds: that the five generated pages still match what the application does. It runs on a pull request touching the manual and on the twelve files those pages are generated from.

**The builds.** `release.yml` builds one channel. A person starts it by hand for a stable release, and `nightly.yml` calls it for a nightly. A stable release is named from the month it is made in and the number of stable releases already made that month — `2026.9.0`, then `2026.9.1` — and its shelf is `releases/latest/`, which is where the page reads from. A nightly is named from the stable release it precedes and the number of commits before it — `2026.9.1-nightly.884` — and its shelf is `releases/nightly/`. Either way it renames what each platform produced to the names above, writes `latest.json` and the two `checksums.txt`, and signs every file. Then it uploads the folder of the version, `releases/v<version>/`, tags the commit and makes the GitHub release, and last uploads the shelf of its channel with `latest.json` after every other file, deletes from the shelf any file this run did not make, purges the shelf, and fetches the feed back over the public address, checking that the downloaded feed is identical to the uploaded one.

**The nightly.** `nightly.yml` runs at 02:00 UTC and on demand. It does nothing when the commit it would build is the commit of the latest nightly release on GitHub; a manual run can set `force`. Otherwise it calls `reports.yml` on Linux and in the macOS virtual machine with both browser engines, and publishes the report. When every test passes, it calls `release.yml` for the nightly channel on that same commit, for all three systems, notarized: the Linux acceptance and end-to-end runs, and the live run in the macOS virtual machine, which uses a real model. A failed live run, or one that did not start because its build failed, holds the release back; a live run that the manual run did not ask for does not. After a release it deletes the nightly releases older than 14 days on GitHub with their tags, the same age at which `release-prune.yml` deletes their files, so no release links to a deleted folder; stable releases are never pruned there. A manual run can set `dry-run-prune` to print what would be deleted and delete nothing. The live run in the guests of mridanga starts after the release and installs the installers this run built; when the run made no release, it skips the scenario of the installed application. A failed scheduled run opens the issue `Nightly failed`, or adds a comment to it while it is open.

**Pruning the builds.** `release-prune.yml` runs at 05:00 UTC and on demand, in the `production` environment. It deletes from `releases/` the folders of the nightlies older than 14 days and of the stable releases beyond the five newest by version, and purges each folder it deleted. It never deletes the version that `releases/latest/latest.json` or `releases/nightly/latest.json` names, read from storage itself. A manual run can set `dry-run` to print what would be deleted and delete nothing.

**Going back.** The nightlies of the last 14 days stay in `releases/`, so any of them can be downloaded by its label. `releases/nightly/latest.json` holds the newest build only, and is not repointed by hand. To make an older nightly the current one, run `release.yml` by hand with the channel `nightly` and `sha` set to that commit; it builds and publishes that commit as a new nightly, and the next scheduled run builds `main` again.

The flatpaks, the snaps and the AppImages are made from what the Linux job built, each in a job of its own, and the Linux checkbox selects all of them. The Linux job also builds the two windows for arm64 on an arm64 runner; that build goes into the arm64 `.deb`, `.rpm`, flatpak, snap and AppImage; the arm64 archive is not a release file. An AppImage is made by `wails3 generate appimage` from the first window, then opened, given the second window and the plugins next to the first, and packed again; its version is queried before the run continues. Both snaps go to the Snap Store as `numen-md`, a stable release to its stable channel and a nightly to edge. Each flatpak is installed from its own bundle before the run continues, and its version is queried, which shows that the GNOME runtime contains the browser the window is linked against.

The Windows job also stages a Microsoft Store package: both programs, the plugins, the logos in `apps/desktop/build/windows/msix/Assets` and an `AppxManifest.xml` with two full-trust applications, Numen Notes and Numen Cards. The `store` job packs it on a Windows runner with MakePri and MakeAppx from the pinned `Microsoft.Windows.SDK.BuildTools` package and keeps `numen-windows.msix` as the workflow artifact `msstore-windows-amd64`. It is not a release file: the package is unsigned, and the Store signs what it hands out.

The changes made since the last stable release are computed before anything is uploaded, and are the body of the GitHub release; `latest.json` contains the address of the release page.

It tags the commit it built only once the folder of the version is up, so no tag points to a failed build, and the shelf is written only after the release exists, so a feed never names a version without its notes. A nightly's release is marked as a prerelease.

`releases/latest/latest.json` is the one file requested repeatedly by installed copies — among them the editor, whose Update Notifier plugin (`md.numen.tools.updater`) requests it every few hours from its own backend, or requests `releases/nightly/latest.json` on the nightly channel, which a build chooses for itself when no channel has been set, from the `-nightly` part of its version (a nightly build starts on the nightly channel and any other build on the stable one; a channel the person chose wins), or the address set in its settings instead — and the pull zone has to be set to cache it for no longer than a minute — today it is set to thirty days.

The page is on one host and the feeds on another, so the `numen-dl` zone has to send `Access-Control-Allow-Origin` for the page to read a feed at all. Until it does, the page keeps the links it was written with, which lead to the newest stable release on the `releases/latest/` shelf under names without a version.

## How long a copy is cached

Two settings on every pull zone, and they are different settings.

**The edge caches files for thirty days**, and each deploy purges the zone it wrote to, so a visitor receives what was last published.

**A browser caches for sixty seconds.** A page refers to the files it was built with, and those names contain a hash of the file content, so a browser that caches a page for longer refers to files that no longer exist: the page loads but its images do not. Sixty seconds is `CacheControlPublicMaxAgeOverride` on the zone, and it is the setting to look at when a change is published and somebody still sees the old version.

## The names on the web

`numen.md`, `www.numen.md`, `docs.numen.md` and `dl.numen.md` respond, each with its own certificate, and each is the value of its `SERVED_FROM` variable. A name is put on the web in three steps: add the hostname to the pull zone, point a CNAME at the zone's `b-cdn.net` address, and request the free certificate — which fails until the CNAME resolves.

## The Microsoft Store

The Store is how the Windows build reaches people signed: the Store signs the package with its own certificate, so SmartScreen does not warn and no code signing certificate of our own is needed.

A packaged Numen keeps what it writes under `%APPDATA%` and `%LOCALAPPDATA%` in a folder of the package, and Windows deletes that folder when the app is uninstalled; a vault stays where it is. Files that an earlier install from `numen-windows-setup.exe` left in `%APPDATA%\numen` are read and changed in place.

What the owner does once, by hand:

1. Open a company developer account for the registered business at <https://storedeveloper.microsoft.com> (Partner Center, Apps and games); the publisher display name is Jiva Studio.
2. Reserve the name "Numen" under Apps and games, New product, MSIX or PWA app.
3. Copy Package/Identity/Name, Package/Identity/Publisher and Package/Properties/PublisherDisplayName from Product management, Product identity into the repository variables `MSSTORE_IDENTITY_NAME`, `MSSTORE_PUBLISHER` and `MSSTORE_PUBLISHER_DISPLAY_NAME`.
4. Run `release.yml` for the stable channel and download the artifact `msstore-windows-amd64` from the run.
5. Create the first submission: upload `numen-windows.msix` under Packages, fill in the listing, the age rating and the pricing (free). In the certification notes, explain `runFullTrust` (the app is a desktop program that starts its plugins as processes), the models and runtimes the plugins download on first use, and the AI features (policy 11.16).

Later submissions can be sent by a workflow through the Microsoft Store submission API, with the `msstore` CLI (`msstore publish`). It needs a Microsoft Entra application added to the Partner Center account as a Manager, and four secrets: `MSSTORE_TENANT_ID`, `MSSTORE_SELLER_ID`, `MSSTORE_CLIENT_ID` and `MSSTORE_CLIENT_SECRET`, plus the product's Store ID as a variable.

## Google Play

Numen Notes for Android (`md.numen.notes`) goes to the internal testing track of Google Play through `notes-android-google-play.yml`. A run binds the core, builds the page and a release bundle signed with the studio's upload key, keeps the bundle as the artifact `numen-notes-android-<version code>`, and uploads it with fastlane (`bundle exec fastlane android internal` in `apps/mobile/notes/fastlane`). It runs by hand, where the input `upload` can leave the upload out, on a pushed tag `notes-android-v<version>`, which always uploads, and from the nightly.

The nightly calls it, and it uploads, when the mobile app changed since the commit of the latest nightly whose Android job put a bundle on the track, by the areas `mobile` and `mobile_fe` of `.github/filters.yml`; with no such nightly among the last 30 runs, or with `force`, it builds anyway. This choice is the mobile app's own: a nightly that builds no desktop release can still upload the phone app, and one that releases the desktop app skips the phone app when nothing of it changed.

The version code is the number of minutes since the start of 2026, read in the job, which runs one at a time across the nightly and runs by hand, so every upload gives a code above the last; the version name is the version the nightly gives the desktop app (`<year>.<month>.<n>-nightly.<build>`), the tag without its prefix, or `<year>.<month>.<run number>` for a run by hand.

Committing an upload through the Play API cancels whatever is in Google review and sends it again unless the commit says otherwise, so the Fastfile commits with `changesInReviewBehavior` set to `ERROR_IF_IN_REVIEW`. While the app has changes in review, Play answers `CHANGES_ALREADY_IN_REVIEW`: the lane skips the upload with a notice and passes, the review goes on, and the next nightly tries again, since it looks for the step `Bundle on the internal testing track`, which runs only after an upload. Any other error of Play fails the run; when Play holds changes it wants sent for review by hand, the upload fails too, and the bundle is not left on the track unsent.

The workflow is given the organization secrets `GOOGLE_PLAY_KEYSTORE_BASE64`, `GOOGLE_PLAY_KEYSTORE_PASSWORD`, `GOOGLE_PLAY_KEY_ALIAS` and `GOOGLE_PLAY_KEY_PASSWORD` for the upload key, and `GOOGLE_PLAY_JSON_KEY`, the key of the service account that uploads. The build reads the upload key from the variables `NUMEN_ANDROID_KEYSTORE`, `NUMEN_ANDROID_KEYSTORE_PASSWORD`, `NUMEN_ANDROID_KEY_ALIAS` and `NUMEN_ANDROID_KEY_PASSWORD`; without them a release build is unsigned, and a debug build never needs them.

Play refuses an upload through its API until the first bundle of an app was uploaded in the console: that one is downloaded from the artifact of a run with `upload` off and uploaded by hand under Testing, Internal testing.

The store listing goes in fastlane's layout, `metadata/android/<locale>/` of `apps/mobile/notes/fastlane`, and `notes-android-google-play-listing.yml` sends it (`fastlane android listing`); with `validate_only` on, Play checks it and keeps nothing. Play ties a listing to a release, so the lane takes the newest bundle of the internal track, and fails while the track holds none.

fastlane runs on the Ruby of `apps/mobile/notes/fastlane/.ruby-version`, which the development shell of `flake.nix` also provides, with the gems of `Gemfile.lock` there.

## TestFlight

Numen Notes for iOS (`md.numen.notes`), an app for the iPhone only, goes to TestFlight through `notes-ios-testflight.yml`, which a person starts by hand: Actions, Numen Notes / iOS / TestFlight, Run workflow, or `gh workflow run notes-ios-testflight.yml -f commit=<hash>`. It builds the head of the chosen branch, or the commit given in `commit`, which the branch must hold. No pull request, push or nightly starts it.

The page and the libraries come from the jobs of `notes-ios.yml`, with the libraries built for a device. One job archives the release build without a signature. The next one runs nothing of the chosen commit: it signs the archive with the App Store profile, checks the signature and uploads the app with its symbols (`bundle exec fastlane ios beta` in `apps/mobile/notes/fastlane`). The certificate stays in a keychain of the run, which the last step deletes after a failure too.

The build number is the number of minutes since the start of 2026, like the version code of Android, and the runs go one at a time. The version is `<year>.<month>.<run number>`.

The lane ends at the upload. It sends nothing to App Review and gives the build to no tester. `ITSAppUsesNonExemptEncryption` is `false` in `Info.plist`: the app encrypts with standard algorithms and is not available in France, so Apple asks for no documents.

The workflow reads the repository secrets `APPLE_DISTRIBUTION_CERTIFICATE` (a p12 file in base64), `APPLE_DISTRIBUTION_CERTIFICATE_PASSWORD` and `APPLE_NOTES_PROVISIONING_PROFILE` (the profile in base64), and the organization secrets `APPLE_STORE_TEAM_ID`, `APPLE_STORE_CONNECT_API_KEY` (the p8 file, as text or in base64), `APPLE_STORE_CONNECT_API_KEY_ID` and `APPLE_STORE_CONNECT_API_KEY_ISSUER`.

## The App Store listing

The texts of Numen Notes in the App Store are `metadata/ios/<locale>/` of `apps/mobile/notes/fastlane`, with `copyright.txt` one folder up, and its screenshots are `screenshots/ios/<locale>/`, which `tools/store-shots` makes. `notes-ios-app-store-listing.yml` sends both. A person starts it by hand: Actions, Numen Notes / iOS / App Store listing, Run workflow.

With `validate_only` on, as it is by default, a run changes nothing. It checks the length of the texts, the names and addresses in them and the size of the screenshots (`node tools/store-shots/checkListing.mjs`). Then it asks App Store Connect whether the app has a version that can be edited and a listing here for its primary language. With `validate_only` off, it makes the same checks and then replaces the texts and all the screenshots of that version (`bundle exec fastlane ios listing validate_only:false`).

A run sends no build, changes no version number, subscription or price, and sends nothing to App Review. fastlane turns off the phased release of the version when it sends the texts, so turn it on afterwards. The categories, the age rating, the privacy answers and the subscriptions are filled in by hand in App Store Connect.

The workflow reads the organization secrets `APPLE_STORE_CONNECT_API_KEY` (the p8 file, as text or in base64), `APPLE_STORE_CONNECT_API_KEY_ID` and `APPLE_STORE_CONNECT_API_KEY_ISSUER`.
