package history

import (
	"context"
	"sync/atomic"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// historySection is the section of the settings of the shell that holds the limits of the history.
const historySection = "history"

// LimitsFile reads the limits of the history the settings set.
type LimitsFile interface {
	ReadLimits() historydomain.Limits
}

// SettingChanges delivers the settings that change, a batch at a time, until the returned function is called.
type SettingChanges interface {
	Subscribe() (<-chan []settingsdomain.Setting, func())
}

// FollowLimits holds the limits of the history in force: those the settings set, read again when one of them
// changes.
type FollowLimits struct {
	file    LimitsFile
	changes SettingChanges
	current atomic.Pointer[historydomain.Limits]
}

// NewFollowLimits returns the use case over the settings and their changes.
func NewFollowLimits(file LimitsFile, changes SettingChanges) *FollowLimits {
	return &FollowLimits{file: file, changes: changes}
}

// GetLimits returns the limits in force. Before any was read it reads them, so a process that does not follow the
// changes takes the limits of its start.
func (u *FollowLimits) GetLimits() historydomain.Limits {
	if limits := u.current.Load(); limits != nil {
		return *limits
	}
	limits := u.file.ReadLimits()
	u.current.CompareAndSwap(nil, &limits)
	return *u.current.Load()
}

// Execute reads the limits now and again each time a setting of the history changes, until ctx ends or the changes
// stop.
func (u *FollowLimits) Execute(ctx context.Context) {
	changes, stop := u.changes.Subscribe()
	defer stop()
	u.read()
	for {
		select {
		case <-ctx.Done():
			return
		case batch, isOpen := <-changes:
			if !isOpen {
				return
			}
			if hasHistorySetting(batch) {
				u.read()
			}
		}
	}
}

func (u *FollowLimits) read() {
	limits := u.file.ReadLimits()
	u.current.Store(&limits)
}

func hasHistorySetting(batch []settingsdomain.Setting) bool {
	for _, one := range batch {
		if len(one.Path) > 1 && one.Path[0] == settingsdomain.AppOwner && one.Path[1] == historySection {
			return true
		}
	}
	return false
}
