package settingswire

import (
	"math"
	"strconv"
	"sync/atomic"
	"time"
)

const (
	// SettingInterval is the name of the setting of the seconds between two passes over every vault while the stream of
	// hints of the server is closed.
	SettingInterval = "syncIntervalSeconds"
	// SettingRemovalDelay is the name of the setting of the seconds a removed file is watched before its removal is sent.
	SettingRemovalDelay = "removalDelaySeconds"
	// SettingReceivedFolder is the name of the setting of the folder received shares go to.
	SettingReceivedFolder = "receivedFolder"
	// SettingOnDemand is the name of the setting that downloads large files only when they are opened.
	SettingOnDemand = "downloadOnDemand"
)

// Options are the settings the running sync reads at each use while the host may set them again.
type Options struct {
	interval        atomic.Int64
	removal         atomic.Int64
	defaultInterval int64
	defaultRemoval  int64
	received        atomic.Pointer[string]
	epochRoot       atomic.Pointer[string]
	onDemand        atomic.Bool
}

// NewOptions returns the options before the first settings, with the seconds of the interval and of the removal delay.
func NewOptions(interval, removalDelay int64) *Options {
	o := &Options{
		interval: atomic.Int64{}, removal: atomic.Int64{}, defaultInterval: interval, defaultRemoval: removalDelay,
		received: atomic.Pointer[string]{}, epochRoot: atomic.Pointer[string]{}, onDemand: atomic.Bool{},
	}
	o.interval.Store(interval)
	o.removal.Store(removalDelay)
	return o
}

// Set reads the options from the values of the settings. A number of seconds that is not a whole number of at least one
// takes the default.
func (o *Options) Set(values map[string]string) {
	o.interval.Store(readSeconds(values[SettingInterval], o.defaultInterval))
	o.removal.Store(readSeconds(values[SettingRemovalDelay], o.defaultRemoval))
	o.received.Store(new(values[SettingReceivedFolder]))
	o.epochRoot.Store(new(values[SettingEpochRoot]))
	o.onDemand.Store(isOnDemandOn(values))
}

func readSeconds(text string, fallback int64) int64 {
	if secs, err := strconv.ParseInt(text, 10, 64); err == nil && secs >= 1 && secs <= int64(math.MaxInt64/int64(time.Second)) {
		return secs
	}
	return fallback
}

func loadText(value *atomic.Pointer[string]) string {
	if text := value.Load(); text != nil {
		return *text
	}
	return ""
}

// GetInterval returns the time between two passes over every vault while the stream of hints is closed.
func (o *Options) GetInterval() time.Duration { return time.Duration(o.interval.Load()) * time.Second }

// GetRemovalDelay returns how long a removed file is watched before its removal is sent.
func (o *Options) GetRemovalDelay() time.Duration {
	return time.Duration(o.removal.Load()) * time.Second
}

// GetReceivedFolder returns the folder received shares go to, empty before the first settings.
func (o *Options) GetReceivedFolder() string { return loadText(&o.received) }

// GetEpochRoot returns the setting of the key the restore epochs are verified against, empty before the first settings.
func (o *Options) GetEpochRoot() string { return loadText(&o.epochRoot) }

// IsOnDemand reports whether large files download only when they are opened.
func (o *Options) IsOnDemand() bool { return o.onDemand.Load() }

func isOnDemandOn(values map[string]string) bool { return values[SettingOnDemand] != "false" }

// GetSessionOptions returns the values of the settings a session is built over, so that a change of one of them starts
// the session again.
func GetSessionOptions(values map[string]string) string {
	return values[SettingEpochRoot] + "\x00" + strconv.FormatBool(isOnDemandOn(values))
}
