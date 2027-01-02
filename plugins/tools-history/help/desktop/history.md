# History

The plugin is off by default. Enable **History** in the plugins of the settings, then run **Open history**.

The tab lists changes made through Numen, newest first, with the file, the action (`Edited`, `Created`, `Moved`, `Removed`) and the source: **You**, **Agent** or a plugin. Filter by source or by part of the file path.

- **Undo** on a change restores the content before an edit, trashes a created file, or puts a moved or removed file back.
- **Undo run** undoes every change of one agent run. Files changed since are kept and listed.
- An undo can be undone.

## Limits

- Changes made by other programs are not listed.
- Only the latest change of a file can be undone. Undo later changes first.
- A change whose earlier content was not kept cannot be undone.
- The history of a vault can be deleted in the settings; with sync on it is deleted on all devices.
