package retention

import "time"

const (
	waitTime = 24 * time.Hour
	// A device used once a day checks at another hour each day, so more than a day can pass between two checks.
	maxAbsence   = 48 * time.Hour
	seenInterval = time.Hour
	// The host stops an idle plugin after three minutes, so the shortest run has room for the checks of two.
	settlingTime = 2 * time.Minute
	maxCheckGap  = 5 * time.Minute
)

// Wait is the time an expired chat is kept, so that newer turns or a newer setting of another device can arrive.
type Wait struct {
	FoundAt time.Time
	SeenAt  time.Time
}

// AddCheck returns the wait after a check that found the chat expired. It starts again after a long absence of the
// device. SeenAt moves once an hour, so not every check changes the wait.
func (w Wait) AddCheck(now time.Time) Wait {
	absence := now.Sub(w.SeenAt)
	if w.FoundAt.IsZero() || absence < 0 || absence > maxAbsence {
		return Wait{FoundAt: now, SeenAt: now}
	}
	if absence >= seenInterval {
		w.SeenAt = now
	}
	return w
}

// IsOver reports whether the chat waited for a day.
func (w Wait) IsOver(now time.Time) bool { return now.Sub(w.FoundAt) >= waitTime }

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
