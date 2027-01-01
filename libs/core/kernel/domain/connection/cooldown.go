package connection

import "time"

const (
	// DefaultCooldown is the wait for a rate limit or a failure of a detected connection with no wait of its own.
	DefaultCooldown = 60 * time.Second
	// MaxCooldown is the longest a connection is set aside for a wait the service asked for.
	MaxCooldown = 10 * time.Minute
)

// GetCooldownEnd returns when the connection can be tried again. An unavailable service that gave no wait
// can be tried at once. A requested wait lasts at most MaxCooldown. A rejected key or a required payment
// sets an editable connection aside until it is edited.
func GetCooldownEnd(id string, reason FailureReason, retryAfter time.Duration, now time.Time) (until time.Time, isForever bool) {
	switch {
	case (reason == FailureReasonRejectedKey || reason == FailureReasonPaymentRequired) && !IsDetected(id):
		return time.Time{}, true
	case retryAfter > 0:
		return now.Add(min(retryAfter, MaxCooldown)), false
	case reason == FailureReasonUnavailable || reason.IsModelDownload():
		return now, false
	default:
		return now.Add(DefaultCooldown), false
	}
}
