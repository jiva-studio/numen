# vm-runners

GitHub Actions self-hosted runners in virtual machines on a Mac host with Parallels Desktop Pro. A listener (`listener/`) serves one runner scale set per system. Every job gets a fresh clone of a golden image, and the clone is deleted after the job.

| Path | Contents |
| --- | --- |
| `listener/` | The scale set listener (Go) and a LaunchAgent template |
| `images/windows/build.sh` | Installs Windows 11 ARM64 unattended from an iso, with a local user `admin`, automatic sign-in and OpenSSH |
| `images/windows/Autounattend.template.xml` | The answer file of that install; the public key is put in at build time |
| `images/windows/provision.ps1` | Installs Node.js, Git, the agent command line tools, yt-dlp, ffmpeg, the Playwright browsers and the runner |
| `images/macos/provision.sh` | The same for macOS |
| `images/linux/provision.sh` | The same for Ubuntu, Debian, Fedora and Arch; the package names are in `packages/` |

The host needs Parallels Desktop Pro (the `prlctl` command line) and a key pair: the public key goes into the images, the private key stays with the listener. A guest is reached over SSH on the shared network of Parallels, so Parallels Tools are not needed for that. A Windows that is not activated is enough for the tests.

## Build a golden image

1. Windows: `images/windows/build.sh <iso> <public key file> numen-windows-11-base`. The iso comes from Microsoft.
2. macOS: put the IPSW of the release on the internal disk of the host (a macOS installer cannot read an IPSW from an external volume: it waits for a permission prompt that nobody sees), then `prlctl create numen-macos-26-base --ostype macos --distribution macosx --restore-image <ipsw>` and `prlctl start`. Turn the network adapter off before Setup Assistant reaches the Apple Account page (`prlctl set <vm> --device-set net0 --disconnect`), because that page takes the keyboard and cannot be left without a pointer. Create the user `admin` with the password `admin`, finish Setup Assistant, turn the network on again, and turn on Remote Login in System Settings, General, Sharing. Over SSH: add the public key to `~/.ssh/authorized_keys`, allow `sudo` without a password (`/etc/sudoers.d/admin`), turn sleep off with `pmset -a displaysleep 0 sleep 0 disksleep 0`, and set automatic sign-in: `sysadminctl -autologin set -userName admin -password admin` writes the setting and `/etc/kcpassword` has to hold the password in the format that file uses.
3. Linux: boot a cloud image of the distribution and open it over SSH with the same key.
4. Copy `provision.ps1`, or the whole folder `images/linux` (the script reads the package lists next to it) or `provision.sh` for macOS, into the guest and run it with `NODE_VERSION` (from `.node-version`), `PLAYWRIGHT_VERSION` (from `package-lock.json`), `RUNNER_VERSION` and `RUNNER_SHA256` (from the runner release) in the environment.
5. Shut the guest down from inside (`shutdown /s /t 0`, `systemctl poweroff`, `sudo shutdown -h now`). A guest stopped with `prlctl stop --kill` right after its first boot loses what it had not written yet.
6. Name the machine `numen-<system>-<version>-golden-<date>`. The listener clones the last name that starts with the prefix it is given, so a new image takes over when it is added, and the old one stays as the way back.

Do not delete a machine with `prlctl delete` when its disk image lives outside the machine folder and another machine uses it: the command deletes the image. Use `prlctl unregister`.

A macOS guest cannot start from a linked clone (its disk becomes a delta image that the virtualization framework of Apple cannot read), and a full `prlctl clone` asks for as much free space as the whole image. The listener therefore copies the image folder with APFS clones (`cp -Rc`), which takes no space until the guest writes, and registers the copy (`-copy-on-write`). A macOS guest also does not report its address, so the listener finds it by its MAC address in the ARP table of the host (`-network-prefix`).

A macOS guest also cannot film its own screen: the permission to record the screen is asked from a person, and a guest started by a job has nobody to ask. The listener films it from the host instead (`-record-addr 10.211.55.2:8099`, `-ffmpeg <path>`): it takes a picture of the screen of the guest with `prlctl capture` twice a second and encodes the pictures into a video. A guest asks for it with `POST /start` and `POST /stop` on that address, and the listener tells guests apart by their address. Windows films itself with ffmpeg and needs none of this.

## Install the listener

Build `listener/` with Go 1.26.11 or later (it is a module of the workspace) and put the binary at `~/.local/bin/numen-vm-listener`. Copy `listener/md.numen.vm-listener.plist.example` to `~/Library/LaunchAgents/md.numen.vm-listener.<system>.plist`, fill in the organization, the runner group, the GitHub App client id and installation id, and the paths of the keys, then:

```sh
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/md.numen.vm-listener.<system>.plist
```

The listener registers the scale set named by `-name` (and reuses it after a restart), takes the jobs that ask for its label, clones the golden machine for each, starts the runner in the signed-in session of the guest, and deletes the clone when the runner ends. After a hard stop GitHub keeps the old session for a short time, and the listener waits for it. Run one listener per system, each with its own `-name`, `-image-prefix` and `-guest-os` (`windows`, `macos` or `posix`). Apple allows two macOS virtual machines at a time per host.
