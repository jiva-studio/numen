package vaultwiring

import (
	"path/filepath"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historylog"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
)

func openHistoryContents(indexPath string) *historyobjects.Objects {
	return historyobjects.New(filepath.Join(filepath.Dir(indexPath), "history"))
}

// RecordHistory returns c with writers that record every write into the history of db within the limits in force.
func RecordHistory(c Parts, db *Index, limits history.Limits) Parts {
	c.Writers.History = historylog.NewRecorder(db.Vaults().History(), openHistoryContents(c.IndexPath), c.Clock, GetEntropy(), limits)
	return c
}

// NewKeepHistoryTrimmed returns the trims that keep the history within the limits in force.
func NewKeepHistoryTrimmed(c Parts, db *Index, limits history.Limits) *history.KeepContentTrimmed {
	trim := history.NewTrimContent(history.TrimContentDeps{
		References: db.Vaults().History(), Entries: db.Vaults().History(), Contents: openHistoryContents(c.IndexPath),
		Clock: c.Clock, Limits: limits,
	})
	return history.NewKeepContentTrimmed(trim, c.Clock)
}

// NewUndoVaultChangeSet returns the undo of a change set in a vault of the list, which moves and removes through the
// steps a person does.
func NewUndoVaultChangeSet(c Parts, db *Index, vaults vaultport.VaultList, move note.MoveFile, remove note.RemoveFile) *note.UndoVaultChangeSet {
	undo := note.NewUndoChangeSet(note.UndoChangeSetDeps{
		Entries: db.Vaults().History(), Contents: openHistoryContents(c.IndexPath),
		Readers: c.Readers, Writers: c.Writers, Move: move, Remove: remove,
		Now: c.Clock, Entropy: GetEntropy(),
	})
	return note.NewUndoVaultChangeSet(vaults, undo)
}

// NewRestoreChange returns the restore of one change of a vault of the list, which moves and removes through the
// steps a person does.
func NewRestoreChange(c Parts, db *Index, vaults vaultport.VaultList, move note.MoveFile, remove note.RemoveFile) *note.RestoreChange {
	return note.NewRestoreChange(note.RestoreChangeDeps{
		Vaults: vaults, Entries: db.Vaults().History(), Contents: openHistoryContents(c.IndexPath),
		Readers: c.Readers, Writers: c.Writers, Creator: c.Writers, Move: move, Remove: remove,
	})
}

// NewListChanges returns the list of the changes of the vaults, with the names of the plugins that made them.
func NewListChanges(db *Index, names history.PluginNames) *history.ListChanges {
	return history.NewListChanges(db.Vaults().History(), names)
}
