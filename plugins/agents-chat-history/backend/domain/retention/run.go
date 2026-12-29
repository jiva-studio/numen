package retention

import "time"

const (
	// The host stops an idle plugin after three minutes, so the shortest run has room for the checks of two.
	settlingTime = 2 * time.Minute
	maxCheckGap  = 5 * time.Minute
)

// Run is the time the device checks the chats without a pause. A sleep of the device or a stop of the plugin ends it.
type Run struct {
	startedAt time.Time
	checkedAt time.Time
}

// AddCheck returns the run after a check, a new one where the last check is too long ago.
func (r Run) AddCheck(now time.Time) Run {
	pause := now.Sub(r.checkedAt)
	if r.startedAt.IsZero() || pause < 0 || pause > maxCheckGap {
		return Run{startedAt: now, checkedAt: now}
	}
	r.checkedAt = now
	return r
}

// IsSettled reports whether the run gave the sync time to bring what changed while the device was away.
func (r Run) IsSettled() bool { return r.checkedAt.Sub(r.startedAt) >= settlingTime }
