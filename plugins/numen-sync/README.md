# Numen Sync

Synchronizes your vaults across devices when you have a subscription. The plugin shows the state of synchronization at the top-right of the editor window, so you can see at a glance whether your vault is up to date.

<!-- more -->

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="screenshots/sync-dark.webp">
  <img alt="The window with the sync badge in the title bar while syncing" src="screenshots/sync-light.webp">
</picture>

## What You Can Do

- **See the state of your vault**: The status shows whether the vault is still synchronizing or already synchronized.
- **Sign in with your identity**: Numen Sync signs in to the sync server with the identity of this device. There is no name to type and no password. A device with no identity does not use Numen Sync: the plugin shows no warning and no card **Synced vaults**, and it signs in once the identity is created.

## The subscription

The changes Sync sends follow the subscription that Numen Account shows on **Identity and licenses**: Numen Account sells and manages it, and Sync reads it from the sync server before it sends.

To cancel, in the app or without it, see [Cancel Numen Sync](https://docs.numen.md/cancel-sync/).

When the server refuses a change, or the grace period of an ended subscription runs, the plugin warns on its page: **Sync needs a subscription**, **Subscription ended: changes are sent until a date** or **Subscription ended: changes stay on this device**. The warning goes away when a pass goes well with an active subscription.

How to cancel, change the card or get an invoice, with the app or without it (by the email you paid with), and what happens to the vaults when the paid time ends, is in the guide [Numen Sync subscription](https://docs.numen.md/sync/).

## Title Bar Status

Numen Sync renders its status in the `titleBar.status` slot at the top-right of the editor window:

- While it asks the backend for the first time after startup, it displays **Syncing…** with a progress indicator.
- Once the backend answers, it displays **Synced**.
- While the device has no identity, the indicator is hidden.
- After a device is revoked, the vault keys move to a new epoch. Until a vault has its key of that epoch, the changes made on this device wait and the status displays **Updating Sync key**; they are sent under the new key once it is there. A change the server refuses as written under an old key makes the plugin read the key again and send it once more, without an error.
- While Numen Sync is chosen and the open vault does not sync, it displays **Not syncing** with the square of a vault that does not sync. A click opens the list of the synced vaults, which names the open vault first with **Click to start syncing**; a click on that row syncs it.

## Settings

- **Sync server**: The address of the server this device syncs with (`https://sync.numen.md` by default). A change takes effect without a restart.
- **Sign-in server**: The address of the account server this device signs in to (`https://account.numen.md` by default). It also holds the chain of the account, the subscription and the link relay. A change takes effect without a restart. An address that is not https, or http on this computer, turns Numen Sync off with a warning that opens this setting.

## How It Works

The plugin runs only on a device where the person chose Numen Sync. A restore from the recovery words that adds this device to an account that exists is recorded as that choice once, at the sync server the plugin uses then (`IsAddedByRestore`, `ChooseRestored`), so the cloud vaults are listed without another step. Until then nothing starts it: not the application, not a change of files, not the views. The title-bar status, the card Synced vaults and the vault flags read without starting the backend (`startsPlugin: false`), and a backend that does not run answers `not_started`, which they read as an identity that has not chosen Numen Sync: the cards show the start and no vault, and the status stays hidden. An action of the person, such as Sync this vault or Get a vault from the cloud, calls the backend, which starts. Before Sync this vault, the window asks the backend whether the backup of the identity is made (`GetOrCreateIdentity`); while it is not, or the device has no identity, the dialog **Back up your identity first** offers the recovery kit and the check of the words on the page Identity and licenses (`app:settings.open` with the setting `backup.kit` or `backup.words`, which creates the identity first on a device with none), and the action goes on by itself once the backup is made. A key store that cannot be read shows its failure in the same dialog with **Open Identity and licenses**. Once the choice holds (the same events that let the sign-in ask the server, a vault linked to the server included), the backend asks the core to keep it (`KeepProcess`), and from then on it stays running while it is enabled and this device has an identity, or is restoring or joining one: the core starts it with the application and starts it again when its process ends (`backend.lifecycle` is `persistent`), and starts and stops it as the identity appears and goes (`backend.requires` is `["identity"]`). When the choice no longer holds, it asks the core to stop keeping it, and it stops once it is idle. Without an identity a call from the window fails with the code `requirement_unmet`, which the cards read as no identity: the card **Synced vaults** is not drawn. It asks the core to sign a challenge of the sign-in server with the key of this device (permission `identity`), so the key never reaches the plugin. The sign-in server opens a session for the device, which the sync server takes as well; the plugin uses the expiry it returns to schedule the next sign-in 60 seconds before it ends and keeps no session token, so it has none to give to authenticated sync requests. When the server refuses the chain of a restored identity that has not joined its account yet, the sign-in waits up to 20 seconds for Numen Account to join it and signs in again. When the server cannot be reached or refuses the sign-in, the plugin warns about it on its page and tries again every 30 seconds. When the server needs another protocol version it warns **Update Numen**. The protocols are `libs/shared/accountprotocol` for the sign-in and `libs/shared/syncprotocol` for the sync.

## Notes sync

The plugin connects a vault to a synced vault of the identity and keeps its markdown notes equal on every computer of the identity. The settings view Vaults lists the vaults of the installation, connects one as a new synced vault or to an existing one, and warns about a copy of a connected folder.

A pass over a vault pulls the changes of the server, applies each by the rule of three hashes (local, base, head) and never overwrites a note that both computers changed, then pushes the notes that changed here. The server holds only sealed blobs and sealed metadata.

A synced vault has a key of each epoch of the account keys: a revoke moves the account to a new epoch, and every connected vault gets a key of it (`rotatevaultkeys`). The metadata of a note, its path included, is sealed with the key of the newest epoch. The `path_hash` of a revision is not: it is an HMAC of the path folded to one case in normal form C, under a key derived from the key of epoch 0 (`note.HashPath`, info `numen-sync/path-hash/v1`), so the same path has the same hash in every epoch and the server keeps two paths that differ only in case or composition apart across rotations. The cost is that a device revoked at a later epoch still holds the key of epoch 0: together with a server that shows it the `path_hash` values, it can test guesses of the names of notes created after its revoke. It cannot open the metadata sealed under the newer keys, which holds the name and the key of the body of each note.

State lives in the store folder of the plugin in each vault: `link.json` (the sync server, the synced vault and its sealed key), `files.json` (the base and the head revision of each note), `feed.json` (the position in the file change feed), `notes.json` (the notes as the last look found them) and `status.json` (when the last pass ended and how many notes wait on a conflict). A link belongs to the sync server it was made with: after the setting `server` changes, the vault is not synced until the person syncs it again, which starts it on the new server with nothing marked as sent.

## How fast changes arrive

The plugin keeps one stream open to the server (`WatchService.WatchChanges`) that carries only hints: the id of a vault and the seq it reached, the heads of the catalog and of the chain, a change of the subscription or of the stored bytes, and the head of a share. A hint above the cursor of a connected vault starts a pass over that vault at once, so a note written on one computer reaches the others in seconds; hints that come before the pass are kept as one, with the highest seq, and a hint the vault already reached starts nothing. A longer catalog or chain, a changed subscription or a share starts a pass over every vault, and a longer chain is read into the core at once. While the stream is open the plugin keeps the chain, the catalog, the subscription and the shares it read, so the passes of a round share one read, and reads only the entries of the catalog after the ones it holds once a hint names a change, but the whole catalog after a hint that a vault was deleted and in the recovery of a vault the server lost; without the stream, or before the stream sent the heads of the account, it keeps them for 30 seconds. A change of files starts a pass only once a changed note is old enough to send (10 seconds) or a removal is due, and only when there is one: the plugin wakes itself at that time. The stream never carries a note and never writes; the pass reads the changes from its own cursor and trusts nothing else. When the stream ends, drops, or is silent for three heartbeats, the plugin opens it again after 1.5 to 3 seconds (a random wait, so devices that lost the stream together do not return together; it doubles up to 2 minutes while the server does not answer), and the first hints name every vault that changed meanwhile. An open refused because the server needs another version of Numen, the device was revoked, it holds no identity, or the server refused the session the open signed in again for, is not tried again until the next sign-in that succeeds. A stream that does not work raises no warning: while it is closed the pass over every vault runs at the interval (`syncIntervalSeconds`, 60 seconds by default) and still warns about a server that is away; once it is open and sent the heads of the account that pass runs about once an hour (45 to 75 minutes). A server that limits the calls names a wait (`Retry-After`): the sign-in and the passes do not call it before that wait, up to five minutes, and a change of files waits too; the warning reads **The sync server is busy. Numen tries again in N minutes.**

## Stopping and deleting the cloud copy

The card Vaults lists every synced vault of the identity from the catalog (`ListRemoteVaults`), with its size from `GetVaultUsage` (`sizeBytes`), also one no device of this installation syncs: such a row reads **Not syncing** and has the item **Delete cloud copy**. **Stop syncing** asks **Keep the cloud copy** or **Delete the cloud copy** (`StopSyncingVault` with `deleteCloudCopy`); a row that is not synced here asks the same question in **Delete the cloud copy of <name>?** (`DeleteCloudVault`). Deleting runs `usecase/catalog` `DeleteCloudVault`: it appends a catalog entry whose body has `removed`, calls `DeleteVault`, then forgets the links of this device. A server failure leaves the vault linked and the person reads its text. The catalog reader skips a vault whose newest entry is removed, and the first step of a pass (`RenameRemoteVault`) forgets the link of a vault another device removed.

## Errors the person reads

The person never reads a file name, an id or a Go error chain. `backend/wire/errorwire` is the one place where a failure of a method becomes a code and a key of `locales/`, with the params of the sentence: every known failure (a missing vault folder, an unreachable server, a plan that does not allow syncing, a full storage, no identity) has a row in its table, and a plain sentence in the locale files that says what happened and what to do, and any other error gets the key of one generic sentence while its full chain goes to the log of the plugin as a warning with the name of the method. The frontend makes the sentence in the language of the window. The core reads one text from a provider and knows no key, so `backend/wire/providerwire` answers it with the English sentence. A new typed failure that a person can meet gets a row in that table and a sentence in every locale file.
