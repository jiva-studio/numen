package vaultwiring

import (
	"path/filepath"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historylog"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
)

// DesktopHistorySize is the bytes the contents of the history take at most on a computer.
const DesktopHistorySize = 500 << 20

// openHistoryContents is the folder of the contents of the history, beside the index.
func openHistoryContents(indexPath string) *historyobjects.Objects {
	return historyobjects.New(filepath.Join(filepath.Dir(indexPath), "history"))
}

// RecordHistory returns c with writers that record every write into the history of db.
func RecordHistory(c Parts, db *Index) Parts {
	c.Writers.History = historylog.NewRecorder(db.Vaults().History(), openHistoryContents(c.IndexPath), c.Clock)
	return c
}

// NewKeepHistoryTrimmed returns the trims that keep the contents of the history within limit bytes.
func NewKeepHistoryTrimmed(c Parts, db *Index, limit int64) *history.KeepContentTrimmed {
	trim := history.NewTrimContent(db.Vaults().History(), openHistoryContents(c.IndexPath), c.Clock, limit)
	return history.NewKeepContentTrimmed(trim, c.Clock)
}

// NewUndoVaultRun returns the undo of an agent run in a vault of the list, which moves and removes through the
// steps a person does.
func NewUndoVaultRun(c Parts, db *Index, vaults vaultport.VaultList, move note.MoveFile, remove note.RemoveFile) *note.UndoVaultRun {
	undo := note.NewUndoRun(note.UndoRunDeps{
		Entries: db.Vaults().History(), Contents: openHistoryContents(c.IndexPath),
		Readers: c.Readers, Writers: c.Writers, Move: move, Remove: remove,
	})
	return note.NewUndoVaultRun(vaults, undo)
}
