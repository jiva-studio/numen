package settingswiring

import (
	"fmt"

	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	historyusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
)

// historyLimitsFile reads the limits of the history from the settings file, and the defaults of the declaration
// when the file cannot be read. A size other than zero replaces the size the file sets.
type historyLimitsFile struct {
	parts Parts
	size  int64
}

func (f historyLimitsFile) ReadLimits() historydomain.Limits {
	defaults := settingsadapter.DefaultHistory()
	limits := defaults.GetLimits()
	file, err := CreateSettingsStore(f.parts).ReadCheckedFile()
	if err != nil {
		f.parts.HandleError(fmt.Errorf("read the history settings: %w", err))
	} else {
		limits = file.History.GetLimits()
	}
	if f.size != 0 {
		limits.Size = f.size
	}
	return limits
}

// NewFollowHistoryLimits returns the limits of the history the settings set, followed through their changes. A size
// other than zero replaces the size the settings set.
func NewFollowHistoryLimits(c Parts, size int64) *historyusecase.FollowLimits {
	return historyusecase.NewFollowLimits(historyLimitsFile{parts: c, size: size}, GetFeed(c))
}
