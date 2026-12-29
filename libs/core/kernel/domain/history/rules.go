package history

import (
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// serviceFolder is the application's own folder of a vault.
const serviceFolder = ".numen/"

// Limits are what the history keeps. Size is the bytes the kept contents take at most, and Age how long an entry is
// kept, without end when zero. MergeWindow is how close two saves of the person are to be one version: the editor
// saves at least every 5 s while a person types. MaxContentSize is the largest note whose content is kept.
type Limits struct {
	Size           int64
	Age            time.Duration
	MergeWindow    time.Duration
	MaxContentSize int64
}

// IsRecorded reports whether a write to the path is an entry of the history. A write of a vault provider is not: it
// brings the writes of other devices, and the history across devices is the revision chain the provider keeps itself.
func IsRecorded(isVaultProvider bool, path string) bool {
	return !isVaultProvider && !strings.HasPrefix(path, serviceFolder)
}

// CanMerge reports whether next replaces the after of last instead of being an entry of its own: both are saves of
// one file by the person, next not before last and at most window after it. A save that brings the file back to its state before last, such
// as the restore of last, is an entry of its own, so the content last wrote stays in the history.
func CanMerge(last, next Entry, window time.Duration) bool {
	return isSaveOfThePerson(last) && isSaveOfThePerson(next) && last.Path == next.Path &&
		!next.Time.Before(last.Time) && next.Time.Sub(last.Time) <= window && next.HashAfter != last.HashBefore
}

func isSaveOfThePerson(e Entry) bool {
	return e.Kind == KindWrite && e.Caller == "" && e.ChangeSet == ""
}

// IsContentKept reports whether the content of the file at the path with size bytes is kept: notes up to maxSize.
func IsContentKept(path string, size, maxSize int64) bool {
	return domain.IsNoteFile(path) && size <= maxSize
}

// Revert is that the entries of ChangeSet undid the change set Reverts, the last of them at Last.
type Revert struct {
	ChangeSet string
	Reverts   string
	Last      Position
}

// MarkReverted sets IsReverted on each entry whose change set is undone after it: a later revert of the change set
// stands. A revert stands while no later revert of its own change set does, so undoing an undo gives the change set
// its changes back.
func MarkReverted(entries []Entry, reverts []Revert) {
	of := make(map[string][]Revert, len(reverts))
	for _, r := range reverts {
		of[r.Reverts] = append(of[r.Reverts], r)
	}
	var isUndone func(changeSet string, after Position) bool
	isUndone = func(changeSet string, after Position) bool {
		return slices.ContainsFunc(of[changeSet], func(r Revert) bool {
			return r.Last.IsAfter(after) && !isUndone(r.ChangeSet, r.Last)
		})
	}
	for i, e := range entries {
		entries[i].IsReverted = e.ChangeSet != "" && isUndone(e.ChangeSet, e.GetPosition())
	}
}
