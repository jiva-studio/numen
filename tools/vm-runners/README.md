# vm-runners

GitHub Actions self-hosted runners in virtual machines on a Mac host. macOS guests run in Tart under runscaler; Windows and Linux guests run in Parallels under the listener in `listener/`. Every job gets a fresh clone of a golden image, and the clone is deleted after the job.

## macOS guests (Tart)

GitHub Actions self-hosted runners in Tart virtual machines on a Mac host. [runscaler](https://github.com/ysya/runscaler) registers a runner scale set, starts one fresh Tart clone of the image `numen-macos-26` for each job and deletes the clone after the job.

| Path | Contents |
| --- | --- |
| `images/macos/build.sh` | Recipe for the image `numen-macos-26` |
| `images/macos/provision.sh` | Runs inside the image build VM |
| `images/numen/flake.nix` | Tools installed with `nix profile install`: Node.js 22 and git |
| `runscaler/config.example.toml` | runscaler config with placeholders |

Apple allows two macOS VMs at a time per host, so `max-runners` must not be above 2.

## The image

The image `numen-macos-26` on the host was made by hand from `ghcr.io/cirruslabs/macos-tahoe-base:latest` and contains: Nix with the profile from `images/numen/flake.nix` (Node.js 22 and git), Playwright Chromium and WebKit of the version in `package-lock.json`, the Claude Code CLI in `/Users/admin/.local/bin`, and the GitHub Actions runner for osx-arm64 in `/Users/admin/actions-runner` with a `.env` that sets the job `PATH` (Nix profile before Homebrew, so Node.js 22 wins over Homebrew's Node.js 24).

`images/macos/build.sh` and `provision.sh` are the written recipe for the same image, without Claude Code. They have not been run to the end: the one run on the host lost the `tart exec` connection while Nix was installing. Check them before relying on them.

When GitHub retires the runner version in the image, jobs stop being picked up. Update the runner in `/Users/admin/actions-runner` of the image (or rebuild it).

## Install runscaler

1. Create a GitHub App for the organization with the permission Self-hosted runners (organization, read and write), install it on the organization and download its private key.
2. Put the key at `~/.config/runner/app.pem` with mode 600. It never goes into the repository.
3. Download the `darwin_arm64` tarball and `checksums.txt` of the latest release from <https://github.com/ysya/runscaler/releases>, check the tarball with `shasum -a 256 -c --ignore-missing checksums.txt`, unpack it and install the binary as `~/.local/bin/runner`. Start it by that full path: another program called `runner` can come first in `PATH`.
4. Copy `runscaler/config.example.toml` to `~/.config/runner/config.toml`, set `url`, `runner-group` and the `github-app.*` values, and set the mode to 600.
5. Install and start the user service:

```sh
~/.local/bin/runner service install --scope user
~/.local/bin/runner status
```

The service is the LaunchAgent `io.github.ysya.runner`. Restart it with `launchctl kickstart -k gui/$(id -u)/io.github.ysya.runner`.

## Parallels guests (Windows and Linux)

Needs Parallels Desktop Pro (the `prlctl` command line) on the host, and a key pair: the public key goes into the images, the private key stays with the listener. A guest is reached over SSH on the shared network of Parallels, so Parallels Tools are not needed for that.

| Path | Contents |
| --- | --- |
| `images/windows/build.sh` | Installs Windows 11 ARM64 unattended from an iso, with a local user `admin`, automatic sign-in and OpenSSH |
| `images/windows/Autounattend.template.xml` | The answer file of that install; the public key is put in at build time |
| `images/windows/provision.ps1` | Installs Node.js, Git, the agent command line tools, yt-dlp, ffmpeg, the Playwright browsers and the runner |
| `images/linux/provision.sh` | The same for Ubuntu, Debian, Fedora and Arch; the package names are in `packages/` |
| `listener/` | The scale set listener (Go) |

The Windows iso comes from Microsoft. A Windows that is not activated is enough for the tests.

### Build a golden image

1. Windows: `images/windows/build.sh <iso> <public key file> numen-windows-11-base`. Linux: boot a cloud image of the distribution and open it over SSH with the same key.
2. Copy `provision.ps1` or `provision.sh` into the guest and run it with `NODE_VERSION` (from `.node-version`), `PLAYWRIGHT_VERSION` (from `package-lock.json`), `RUNNER_VERSION` and `RUNNER_SHA256` (from the runner release) in the environment.
3. Shut the guest down from inside (`shutdown /s /t 0`, `systemctl poweroff`). A guest stopped with `prlctl stop --kill` right after its first boot loses what it had not written yet.
4. Name the machine `numen-<system>-<version>-golden-<date>`. The listener clones the last name that starts with the prefix it is given, so a new image takes over when it is added, and the old one stays as the way back.

Do not delete a machine with `prlctl delete` when its disk image lives outside the machine folder and another machine uses it: the command deletes the image. Use `prlctl unregister`.

### Install the listener

Build `listener/` with Go 1.27.3 or later (it is a module of its own, outside `go.work`) and put the binary at `~/.local/bin/numen-vm-listener`. Copy `listener/md.numen.vm-listener.plist.example` to `~/Library/LaunchAgents/md.numen.vm-listener.windows.plist`, fill in the organization, the runner group, the GitHub App client id and installation id, and the paths of the keys, then:

```sh
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/md.numen.vm-listener.windows.plist
```

The listener registers the scale set named by `-name` (and reuses it after a restart), takes the jobs that ask for its label, clones the golden machine for each, starts the runner in the signed-in session of the guest, and deletes the clone when the runner ends. After a hard stop GitHub keeps the old session for a short time, and the listener waits for it. Run one listener per system, each with its own `-name`, `-image-prefix` and `-guest-os`.
