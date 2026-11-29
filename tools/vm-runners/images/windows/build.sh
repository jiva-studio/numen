#!/bin/bash
# Builds the Windows 11 ARM64 base image in Parallels, unattended. Run on the Mac that hosts the guests.
#   build.sh <windows-arm64.iso> <ssh-public-key-file> [vm-name]
# Afterwards run provision.ps1 in the guest (see ../../README.md) and shut it down; that is the golden image.
set -euo pipefail

iso=${1:?path of the Windows 11 ARM64 iso}
public_key_file=${2:?public key that opens the guest}
vm=${3:-numen-windows-11-base}
here="$(cd "$(dirname "$0")" && pwd)"
tools="/Applications/Parallels Desktop.app/Contents/Resources/Tools"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/answer"
sed "s#__PUBLIC_KEY__#$(tr -d '\n' < "$public_key_file" | sed 's/[#&]/\\&/g')#" "$here/Autounattend.template.xml" > "$work/answer/Autounattend.xml"
xmllint --noout "$work/answer/Autounattend.xml"
cp "$tools/igt_arm64.exe" "$work/answer/IGT_ARM64.exe"
cp -R "$tools/prl_tg" "$work/answer/prl_tg"
cp -R "$tools/netkvm" "$work/answer/netkvm"
hdiutil makehybrid -quiet -iso -joliet -default-volume-name ANSWER -o "$work/answer.iso" "$work/answer"

prlctl stop "$vm" --kill > /dev/null 2>&1 || true
prlctl delete "$vm" > /dev/null 2>&1 || true
prlctl create "$vm" --distribution win-11
prlctl set "$vm" --cpus 4 --memsize 8192
prlctl set "$vm" --device-set hdd0 --size 65536
prlctl set "$vm" --shf-host off --shared-profile off --shared-cloud off --smart-mount off
prlctl set "$vm" --device-set cdrom0 --image "$iso" --connect
prlctl set "$vm" --device-add cdrom --image "$work/answer.iso"
prlctl set "$vm" --device-add cdrom --image "$tools/prl-tools-win-arm.iso"
prlctl set "$vm" --device-set cdrom1 --connect
prlctl set "$vm" --device-set cdrom2 --connect
prlctl set "$vm" --device-bootorder "cdrom0 hdd0"
prlctl start "$vm"

# The installer asks for a key press to boot from the disc, and the setup stops at the licence page until it is accepted.
for _ in $(seq 1 25); do prlctl send-key-event "$vm" -s 57 -e press -d 100 > /dev/null 2>&1 || true; sleep 1; done
installed=0
for _ in $(seq 1 90); do
  if prlctl exec "$vm" cmd /c ver > /dev/null 2>&1; then
    installed=1
    break
  fi
  prlctl send-key-event "$vm" -s 28 -e press -d 100 > /dev/null 2>&1 || true
  sleep 20
done
if [ "$installed" != 1 ]; then
  echo "$vm did not finish the installation in time" >&2
  exit 1
fi
prlctl set "$vm" --shf-guest off --shf-guest-automount off --sh-app-guest-to-host off --sh-app-host-to-guest off
echo "$vm is installed; run provision.ps1 in it"
