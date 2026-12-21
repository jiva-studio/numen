---
title: Your identity and its backup
description: What your Numen identity is, how to back it up with the recovery kit or the recovery words, and how to restore it, add a device or remove one.
---

Your identity is how Numen services know you: no email and no password. Your devices use it to recognize each other, and your subscription to Numen Sync belongs to it. Numen creates it on this device the first time you use Numen Sync or Numen Compute, or buy a subscription. Until you back it up, it lives only on this device; 12 recovery words bring it back on another one.

You find it in the settings, on the page **Identity and licenses**.

## Back up your identity

While the identity has no backup, the Identity card shows **Back up your identity**: "Your identity is kept only on this device. Save the recovery kit or check the recovery words, so you can bring it back if you lose this device." The reminder stays until the backup is made. There are two ways:

- **Download recovery kit** saves three printed sheets as one PDF, "Numen recovery kit.pdf" by default. Any two of the three sheets restore your identity; one alone reveals nothing. Print them, keep them in different places, then delete the file from Downloads. After the file is saved, Numen asks you to check three of the words.
- **Check the words** shows the 12 recovery words. Write them down in order, press **I wrote the words down**, then enter the three words Numen asks for and press **Continue**.

Numen asks for your system password, Touch ID or Windows Hello before it shows the words, where the system has such a check. The backup counts only when you entered the three words correctly. A wrong word keeps the dialog open; nothing is lost, try again.

Numen Sync, **Subscribe** and **I have a key** ask for the backup first, because your synced vaults and your subscription belong to the identity. Numen Compute works without it.

## Where the words are until the backup

Until the backup, Numen keeps the recovery words on this device, beside the key of the identity, in the system keychain. On Linux without a reachable keyring, they are in the key file next to Numen's settings, protected by the passphrase you chose or as a plain file if you chose that (see [Install](/install/)). Once the backup is made, Numen deletes the words from the device. Afterwards **Download recovery kit** asks you for the 12 words or two sheets of an earlier kit.

Neither Numen nor support can recover the words. We never receive them.

## Without a backup

If you lose this device before the backup, and no other device is linked to the identity, the identity is gone, with what it used of Numen Compute. Nothing you paid for and no synced vault is lost this way, because both wait for the backup.

After the backup, losing the words and all your devices loses access to your vaults in the cloud: they are encrypted with your identity, and nobody else holds the key. The notes on your computers stay.

## Restore on a new device

On the page **Identity and licenses** of the new device, open **Restore** and choose:

- **Recovery words**, and type the 12 words;
- **Recovery kit**, and scan the QR codes of two sheets with the camera, or type the words of two sheets.

The identity, its fingerprint and its subscription come back. A device restored from the words or from two sheets counts as backed up.

If the new device already has an identity without a backup, Numen asks **Replace the identity of this device?** first. Its free use of Numen Compute goes with it.

## Add a device by QR code

1. On a device that has your identity, open **Identity and licenses** and press **Link a new device** under **Devices**. A QR code appears.
2. On the new device, choose **Use existing** and scan the code.
3. Compare the fingerprint both devices show, then press **Link device** on the first one.

The new device then has the same identity. It needs no backup of its own once the identity has one. If the new device already has an identity without a backup, Numen asks **Replace the identity of this device?** first, as for a restore.

## Remove a device

Under **Devices**, right-click the row of another device and choose **Remove**. Numen asks **Remove this device?** and names its fingerprint. The device loses access to your identity and your vaults in the cloud; the files on that device stay.

## A purchase does not bring back data

A license key or a subscription is not part of the identity. Entering your key on a new identity gives that identity the subscription, but not the vaults of the old one: they can be read only with the old identity, from its recovery words, its kit or one of its devices. See [Subscribe to Numen Sync](/subscribe-sync/).

## An identity you no longer use

An identity that holds nothing but its sign-ins is deleted from the account server 30 days after its last use; any other identity 12 months after its last use or after the end of its last paid period, whichever is later. There is no warning, and the next use opens a new, empty account. The vaults of a subscription that ended are deleted 60 days after the paid period ends. The [Privacy Policy](https://numen.md/privacy) has the details.
