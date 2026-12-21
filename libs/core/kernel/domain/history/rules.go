package history

import (
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	// serviceFolder is the application's own folder of a vault.
	serviceFolder = ".numen/"
	// mergeWindow is how close two saves of the person are to be one version. The editor saves at least every
	// 5 s while a person types.
	mergeWindow = 10 * time.Second
	// MaxContentSize is the largest file whose content is kept.
	MaxContentSize = 1 << 20
)

// IsRecorded reports whether a write to the path is an entry of the history. A write of a vault provider is not: it
// brings the writes of other devices, and the history across devices is the revision chain the provider keeps itself.
func IsRecorded(isVaultProvider bool, path string) bool {
	return !isVaultProvider && !strings.HasPrefix(path, serviceFolder)
}

// CanMerge reports whether next replaces the after of last instead of being an entry of its own: both are saves of
// one file by the person, at most mergeWindow apart. A save that brings the file back to its state before last, such
// as the restore of last, is an entry of its own, so the content last wrote stays in the history.
func CanMerge(last, next Entry) bool {
	return isSaveOfThePerson(last) && isSaveOfThePerson(next) && last.Path == next.Path &&
		next.Time.Sub(last.Time) <= mergeWindow && next.HashAfter != last.HashBefore
}

func isSaveOfThePerson(e Entry) bool {
	return e.Kind == KindWrite && e.Caller == "" && e.Run == ""
}

// IsContentKept reports whether the content of the file at the path with size bytes is kept: notes up to
// MaxContentSize.
func IsContentKept(path string, size int64) bool {
	return domain.IsNoteFile(path) && size <= MaxContentSize
}
