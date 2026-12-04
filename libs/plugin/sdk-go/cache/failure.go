package cache

import "time"

// failureLog records when the last load of a key failed and holds new loads of that key back for the backoff.
// The cache guards it with its own lock.
type failureLog struct {
	backoff  time.Duration
	failedAt map[string]time.Time
}

func (l *failureLog) record(key string, at time.Time) {
	if l.failedAt == nil {
		l.failedAt = make(map[string]time.Time)
	}
	l.failedAt[key] = at
}

func (l *failureLog) clear(key string) {
	delete(l.failedAt, key)
}

func (l *failureLog) hasFailed(key string) bool {
	_, isFailed := l.failedAt[key]
	return isFailed
}

func (l *failureLog) isBackingOff(key string, now time.Time) bool {
	failedAt, isFailed := l.failedAt[key]
	if l.backoff <= 0 || !isFailed {
		return false
	}
	return now.Sub(failedAt) < l.backoff
}
