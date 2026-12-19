package history

import (
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	// syncCaller is the plugin that brings the writes of other devices. It is not an author: the history across
	// devices is the revision chain it keeps itself.
	syncCaller = "md.numen.tools.sync"
	// serviceFolder is the application's own folder of a vault.
	serviceFolder = ".numen/"
	// mergeWindow is how close two saves of the person are to be one version. The editor saves at least every
	// 5 s while a person types.
	mergeWindow = 10 * time.Second
	// MaxContentSize is the largest file whose content is kept.
	MaxContentSize = 1 << 20
)

// IsRecorded reports whether a write of the caller to the path is an entry of the history.
func IsRecorded(caller, path string) bool {
	return caller != syncCaller && !strings.HasPrefix(path, serviceFolder)
}

// CanMerge reports whether next replaces the after of last instead of being an entry of its own: both are saves of
// one file by the person, at most mergeWindow apart.
func CanMerge(last, next Entry) bool {
	return isSaveOfThePerson(last) && isSaveOfThePerson(next) && last.Path == next.Path &&
		next.Time.Sub(last.Time) <= mergeWindow
}

func isSaveOfThePerson(e Entry) bool {
	return e.Kind == KindWrite && e.Caller == "" && e.Run == ""
}

// IsContentKept reports whether the content of the file at the path with size bytes is kept: notes up to
// MaxContentSize.
func IsContentKept(path string, size int64) bool {
	return domain.IsNoteFile(path) && size <= MaxContentSize
}
