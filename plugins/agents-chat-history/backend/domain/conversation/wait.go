package conversation

import "time"

const (
	waitTime = 24 * time.Hour
	// A device used once a day checks at another hour each day, so more than a day can pass between two checks.
	maxAbsence   = 48 * time.Hour
	seenInterval = time.Hour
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
