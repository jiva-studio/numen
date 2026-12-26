// Package history holds the values of the history of a vault: the writes made through the core, with their author
// and the agent run they were made for, and the rules of what is recorded and kept.
package history

import (
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ErrContentNotKept is the content of a version that was never kept, was dropped, or does not match its hash.
var ErrContentNotKept = errors.New("the content of this version is not kept")

// ErrEntryNotFound is an entry id the history of the vault does not hold.
var ErrEntryNotFound = errors.New("the history holds no such change")

// ErrChangedSince is a restore of an entry that is not the latest of its file: a later change would be lost.
var ErrChangedSince = errors.New("the file changed after this change")

// ErrNoRun is an undo that names no run. The writes of the person carry no run, so an empty run would undo them.
var ErrNoRun = errors.New("no run is named")

// Kind is what a write did to a file.
type Kind string

const (
	// KindWrite replaced the content of a file.
	KindWrite Kind = "write"
	// KindCreate made a file where there was none.
	KindCreate Kind = "create"
	// KindMove moved a file to another path.
	KindMove Kind = "move"
	// KindRemove moved a file into the trash, or deleted it.
	KindRemove Kind = "remove"
)

// EntryID is the place of an entry in the history of the vaults.
type EntryID int64

// Entry is one write through the core to a file of a vault, with ID its place in the history. Path is where the file
// is after the write; PathBefore is where a move or a removal found it, and empty for a write and a creation. A hash
// is the SHA-256 of the content, and empty where there was no file. Caller is the plugin that made the write, empty
// for the person, and Run the agent run it was made for. IsRunUndone is set once an undo of the run has gone over it.
type Entry struct {
	ID         EntryID
	Kind       Kind
	Path       string
	PathBefore string
	HashBefore string
	HashAfter  string
	Caller     string
	Run        string
	Time       time.Time

	IsRunUndone bool
}

// Source is who made the entries a listing keeps.
type Source string

const (
	// SourceAll keeps every entry.
	SourceAll Source = ""
	// SourcePerson keeps the writes of the person: no caller and no run.
	SourcePerson Source = "person"
	// SourceAgent keeps the writes made for an agent run.
	SourceAgent Source = "agent"
	// SourcePlugin keeps the writes of plugins outside an agent run, only those of Query.Caller when it is set.
	SourcePlugin Source = "plugin"
)

// MaxPageSize is how many entries one listing returns at most, and when the query names no limit.
const MaxPageSize = 200

// Query is which entries of a vault a listing returns, newest first: those older than the entry Before (all when
// zero), at most Limit of them, whose path or path before contains Path ignoring case, made by Source.
type Query struct {
	Before EntryID
	Limit  int
	Path   string
	Source Source
	Caller string
}

// GetLimit returns how many entries a page of the query holds: Limit, or MaxPageSize when Limit is not within 1 and
// MaxPageSize.
func (q Query) GetLimit() int {
	if q.Limit <= 0 || q.Limit > MaxPageSize {
		return MaxPageSize
	}
	return q.Limit
}

// Version is a file as a write found it or left it: its hash, and its content when HasContent is set. A hash is
// empty where there was no file, and where the file was not read.
type Version struct {
	Hash       string
	Content    []byte
	HasContent bool
}

// Change is a write through the core as the vault writer saw it under the write lock of the vault.
type Change struct {
	Vault      domain.VaultID
	Kind       Kind
	Path       string
	PathBefore string
	Before     Version
	After      Version
}

// StoredContent is one kept content: its hash, the bytes it takes on disk and when it was last written.
type StoredContent struct {
	Hash string
	Size int64
	Time time.Time
}

// UndoResult is what an undo of an agent run did: the files it gave back their state before the run, and the files
// it left as they are because they changed since.
type UndoResult struct {
	Undone []string
	Kept   []string
}
