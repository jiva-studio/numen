package connection

import "time"

const (
	// DefaultCooldown is how long a connection is set aside when the service gave no wait.
	DefaultCooldown = 60 * time.Second
	// MaxCooldown is the longest a connection is set aside for a wait the service asked for.
	MaxCooldown = 10 * time.Minute
)

// GetCooldownEnd returns when the connection of the id, set aside at now for the reason, is tried again:
// after retryAfter, at most MaxCooldown, where the service asked for a wait, and after DefaultCooldown
// where it did not. A rejected key or a payment required sets a connection aside until it is edited, which
// is isForever; a detected connection cannot be edited, so its cooldown ends in time.
func GetCooldownEnd(id string, reason FailureReason, retryAfter time.Duration, now time.Time) (until time.Time, isForever bool) {
	switch {
	case (reason == FailureReasonRejectedKey || reason == FailureReasonPaymentRequired) && !IsDetected(id):
		return time.Time{}, true
	case retryAfter > 0:
		return now.Add(min(retryAfter, MaxCooldown)), false
	default:
		return now.Add(DefaultCooldown), false
	}
}
