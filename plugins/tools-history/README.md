# History (`md.numen.tools.history`)

The changes made to the files of a vault through Numen: what you edited, what agents wrote for you and what plugins changed, newest first, with undo.

<!-- more -->

## What You Can Do

- **See every change**: Each row shows the time, the file, the action (`Edited`, `Created`, `Moved`, `Removed`) and its source: `You` for your own edits, `Agent` for the writes of an agent run, or the name of the plugin that made it.
- **Group an agent run**: The changes of one agent run stand together under a row of the run.
- **Filter and search**: Choose a source (`You`, `Agent`, `Plugins` or one plugin) and filter by part of the file path. When the window lists several vaults, choose the vault.
- **Undo a change**: `Undo` on a row gives the file the state it had before that change: its content before for an edit, the trash for a created file, its old place for a move or a removal. Only the latest change of a file is undone, so a later change is never lost; the row says why when a change cannot be undone.
- **Undo an agent run**: `Undo run` undoes every change of the run and lists the files undone and the files kept because they changed since.
- **Undo an undo**: An undo is listed as your own changes under a row `Undo`, and its `Undo` button brings the undone changes back.

Changes made by other programs are not in the history. An undo is recorded as your own change.

On the desktop the plugin is disabled by default. Enable it, then run **Open history** to open the tab.

## On the phone

"More" beside the recent notes opens the history of the current vault. The changes are grouped by day; the changes of one agent run are one row that opens, and consecutive edits of one file are one row. A tap on a file opens its note. The phone has no undo and no filters.
