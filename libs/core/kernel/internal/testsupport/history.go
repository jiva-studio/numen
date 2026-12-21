package testsupport

import (
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

// HistoryLimits are the limits a history of a test is kept within, the defaults of the settings until the test
// changes them.
type HistoryLimits struct {
	Limits historydomain.Limits
}

// NewHistoryLimits returns the default limits: 500 MB of contents, entries kept without end, saves 10 s apart
// merged, and notes up to 1 MB kept.
func NewHistoryLimits() *HistoryLimits {
	return &HistoryLimits{Limits: historydomain.Limits{
		Size: 500 << 20, MergeWindow: 10 * time.Second, MaxContentSize: 1 << 20,
	}}
}

// GetLimits returns the limits in force.
func (l *HistoryLimits) GetLimits() historydomain.Limits { return l.Limits }
