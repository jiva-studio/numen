package sourcebridge

import "time"

// WaitForAnnouncements returns once no announcement of a model change is running.
func (b *Source) WaitForAnnouncements() {
	b.announceMu.Lock()
	defer b.announceMu.Unlock()
}

// IsListenerLockFree reports whether the embedder holds the lock that guards its listeners.
func (b *Source) IsListenerLockFree() bool {
	if !b.changeMu.TryLock() {
		return false
	}
	b.changeMu.Unlock()
	return true
}

// SetRetryGap sets how long a source waits after a failed read before a use of it reads it again, until the
// test ends.
func SetRetryGap(t interface{ Cleanup(func()) }, gap time.Duration) {
	previous := retryGap
	retryGap = gap
	t.Cleanup(func() { retryGap = previous })
}
