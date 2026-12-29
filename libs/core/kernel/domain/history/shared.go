package history

import (
	"cmp"
	"errors"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/pathscope"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultdata"
)

const (
	// DataID is the id of the history among the data of a vault that the application declares.
	DataID = "history"
	// FilesFolder is the folder of the service folder the files of the history are in.
	FilesFolder = "history"
	// FileSizeLimit is the size past which a file of the history is closed.
	FileSizeLimit = 256 << 10
	// FileVersion is the version of the format of a file of the history.
	FileVersion = 1
	// MaxSharedContentSize is the largest content a file of the history holds: the most the setting of the largest
	// note whose content is kept allows.
	MaxSharedContentSize = 100 << 20
	// SkippedFile marks an entry that is written to no file.
	SkippedFile = "-"
)

// ErrNewerFile is a file of the history in a format of a newer version.
var ErrNewerFile = errors.New("the history file is of a newer version")

// ErrDamagedFile is a file of the history that cannot be read or holds what such a file must not.
var ErrDamagedFile = errors.New("the history file is damaged")

// SharedEntry is an entry with the ULID that names it on every device.
type SharedEntry struct {
	UID   string
	Entry Entry
}

// File is what a file of the history holds: entries, and the contents they name by hash.
type File struct {
	Entries  []SharedEntry
	Contents map[string][]byte
}

// FileState is what a device knows of a file of the history of a vault. LastTime is the time of the latest entry of
// the file, and zero for a file that was not read. IsCurrent is set on the file the device adds its entries to.
type FileState struct {
	Name      string
	Size      int64
	ModTime   time.Time
	LastTime  time.Time
	IsCurrent bool
}

// IsFileName reports whether name is a file of the history, relative to the service folder.
func IsFileName(name string) bool {
	return vaultdata.Entry{Mask: FilesFolder + "/*.db"}.IsNaming(name)
}

// IsValid reports whether the entry is one a device can have written: a known kind, clean relative paths
// outside the service folder, and hashes of the right form. It does not check the form of the ULID.
func (s SharedEntry) IsValid() bool {
	e := s.Entry
	switch e.Kind {
	case KindWrite, KindCreate, KindMove, KindRemove:
	default:
		return false
	}
	return isVaultPath(e.Path) && (e.PathBefore == "" || isVaultPath(e.PathBefore)) &&
		isHash(e.HashBefore) && isHash(e.HashAfter)
}

func isVaultPath(name string) bool {
	if name == "" || name != path.Clean(name) || path.IsAbs(name) || strings.ContainsAny(name, "\\\x00") {
		return false
	}
	first, _, _ := strings.Cut(name, "/")
	return !pathscope.IsDotElement(first) && !strings.EqualFold(first+"/", serviceFolder)
}

func isHash(hash string) bool {
	return hash == "" || len(hash) == 64 && strings.Trim(hash, "0123456789abcdef") == ""
}

// SelectExpired returns the files to delete, oldest last entry first: those whose last entry is before cutoff, and
// then the oldest ones until the rest takes at most size bytes. A zero cutoff expires no file by age, and a file
// that was not read is neither selected nor counted.
func SelectExpired(files []FileState, cutoff time.Time, size int64) []FileState {
	var read []FileState
	var total int64
	for _, one := range files {
		if !one.LastTime.IsZero() {
			read = append(read, one)
			total += one.Size
		}
	}
	slices.SortFunc(read, func(a, b FileState) int {
		return cmp.Or(a.LastTime.Compare(b.LastTime), strings.Compare(a.Name, b.Name))
	})
	count := 0
	for _, one := range read {
		if !one.LastTime.Before(cutoff) && total <= size {
			break
		}
		total -= one.Size
		count++
	}
	return read[:count]
}
