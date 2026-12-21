package settings

import (
	"strings"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

// History is the settings section of what the history of the vaults keeps: the value of each history.* key the
// declaration of the shell holds, by the name below the section. Sizes are in megabytes, the age in days and the
// merge window in seconds.
type History map[string]any

const (
	historyKeyPrefix = "history."
	megabyte         = 1 << 20
	day              = 24 * time.Hour
)

// DefaultHistory returns the history settings the declaration of the shell gives.
func DefaultHistory() History {
	h := History{}
	for _, declared := range readAppDeclaration() {
		if name, isHistory := strings.CutPrefix(declared.Key, historyKeyPrefix); isHistory {
			h[name] = declared.Default
		}
	}
	return h
}

func (h *History) reset(key string) {
	name, isHistory := strings.CutPrefix(key, historyKeyPrefix)
	if !isHistory {
		return
	}
	if *h == nil {
		*h = History{}
	}
	(*h)[name] = getAppDefault(key)
}

// GetLimits converts the megabytes, days and seconds of the section; a value the section lacks is the default of
// the declaration.
func (h *History) GetLimits() historydomain.Limits {
	return historydomain.Limits{
		Size:           int64(h.getNumber("size") * megabyte),
		Age:            time.Duration(h.getNumber("days") * float64(day)),
		MergeWindow:    time.Duration(h.getNumber("mergeSeconds") * float64(time.Second)),
		MaxContentSize: int64(h.getNumber("maxNoteSize") * megabyte),
	}
}

func (h *History) getNumber(name string) float64 {
	if number, isNumber := (*h)[name].(float64); isNumber {
		return number
	}
	return getAppNumber(historyKeyPrefix + name)
}
