# Sync status, conflicts and removed files, on the computer

The status is at the top right of the window: Syncing, Synced, Not syncing, Paused, Needs attention, Updating Sync key. Settings, Sync, card Synced vaults shows each vault with its last sync.

## What syncs

Notes and other files of the vault. Not synced: the folders .numen, .git and .trash; .DS_Store, thumbs.db, desktop.ini; names that start with ~$ or end with .tmp, .part or ~. Two names that differ only in letter case cannot both sync.

## Changed on two devices

Notes are not merged. The version from the cloud keeps the name, and the version of this computer is saved beside it as "name (conflict 2027-01-02).md". The person compares the two and deletes the one they do not need.

## Removed files

A removal syncs to other devices; a note removed this way goes to the trash of the vault. When many files disappear at once, sync pauses. Choose Remove the files (every synced device removes them) or Keep the files. Let the person choose; do not choose for them.

## Messages

- Sync needs a subscription, or Subscription ended: changes stay on this device. Nothing on the device is deleted.
- Cloud storage is full: free space or take a larger plan.
- Updating Sync key: after a device was removed; changes wait and are sent afterwards.
- This device was revoked: it was removed from the identity. Link it or restore the identity again.
- Update Numen: install the new version.
