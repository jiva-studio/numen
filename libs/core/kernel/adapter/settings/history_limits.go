package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

// HistoryLimits are the limits of the history the settings file sets. The file is read again only when its time or
// size changed, so a write of the vault costs a stat of the file.
type HistoryLimits struct {
	store  *Store
	size   int64
	report func(error)
	lock   sync.Mutex
	stamp  fileStamp
	limits *historydomain.Limits
}

// fileStamp is what tells one version of the settings file from another.
type fileStamp struct {
	isFound bool
	size    int64
	time    time.Time
}

// NewHistoryLimits returns the limits of the history of the settings in store. A size other than zero replaces the
// size the file sets; a file that cannot be read goes to report and leaves the defaults of the declaration.
func NewHistoryLimits(store *Store, size int64, report func(error)) *HistoryLimits {
	return &HistoryLimits{store: store, size: size, report: report}
}

// GetLimits reads the file again when it changed since the last call.
func (h *HistoryLimits) GetLimits() historydomain.Limits {
	stamp := h.readStamp()
	h.lock.Lock()
	defer h.lock.Unlock()
	if h.limits == nil || stamp != h.stamp {
		limits := h.readLimits()
		h.limits, h.stamp = &limits, stamp
	}
	return *h.limits
}

func (h *HistoryLimits) readStamp() fileStamp {
	path, err := h.store.getPath()
	if err != nil {
		return fileStamp{}
	}
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{isFound: !errors.Is(err, fs.ErrNotExist)}
	}
	return fileStamp{isFound: true, size: info.Size(), time: info.ModTime()}
}

func (h *HistoryLimits) readLimits() historydomain.Limits {
	defaults := h.store.files.GetDeclaration().CreateDefaultFile()
	limits := defaults.GetHistoryLimits()
	file, err := h.store.ReadCheckedFile()
	if err != nil {
		h.report(fmt.Errorf("read the history settings: %w", err))
	} else {
		limits = file.GetHistoryLimits()
	}
	if h.size != 0 {
		limits.Size = h.size
	}
	return limits
}
