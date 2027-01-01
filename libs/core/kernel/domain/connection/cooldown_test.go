package connection_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
)

func TestGetCooldownEnd(t *testing.T) {
	const saved = "c0000000a"
	detected := connection.GetDetectedID("md.example.kite/server", "Kite")
	now := time.Date(2026, 9, 3, 11, 4, 5, 0, time.UTC)
	for _, c := range []struct {
		name       string
		id         string
		reason     connection.FailureReason
		retryAfter time.Duration
		wait       time.Duration
		isForever  bool
	}{
		{"60 seconds without a wait of the service", saved, connection.FailureReasonRateLimited, 0, 60 * time.Second, false},
		{"an unavailable service without a wait", saved, connection.FailureReasonUnavailable, 0, 0, false},
		{"model download in progress", saved, connection.FailureReasonModelDownloading, time.Second, time.Second, false},
		{"model download failed", saved, connection.FailureReasonModelDownloadFailed, 0, 0, false},
		{"network error", saved, connection.FailureReasonModelDownloadNetwork, 0, 0, false},
		{"storage error", saved, connection.FailureReasonModelDownloadStorage, 0, 0, false},
		{"no space", saved, connection.FailureReasonModelDownloadNoSpace, 0, 0, false},
		{"the wait of the service", saved, connection.FailureReasonRateLimited, 5 * time.Second, 5 * time.Second, false},
		{"a wait of ten minutes", saved, connection.FailureReasonUnavailable, 10 * time.Minute, 10 * time.Minute, false},
		{"a longer wait is cut to ten minutes", saved, connection.FailureReasonRateLimited, 3 * time.Hour, 10 * time.Minute, false},
		{"a rejected key lasts until an edit", saved, connection.FailureReasonRejectedKey, 5 * time.Second, 0, true},
		{"a required payment lasts until an edit", saved, connection.FailureReasonPaymentRequired, 0, 0, true},
		{"a rejected key of a detected connection", detected, connection.FailureReasonRejectedKey, 0, 60 * time.Second, false},
		{"a required payment of a detected connection", detected, connection.FailureReasonPaymentRequired, 5 * time.Second, 5 * time.Second, false},
	} {
		until, isForever := connection.GetCooldownEnd(c.id, c.reason, c.retryAfter, now)
		want := now.Add(c.wait)
		if c.isForever {
			want = time.Time{}
		}
		if !until.Equal(want) || isForever != c.isForever {
			t.Errorf("%s: until %v, forever %v, want %v, %v", c.name, until, isForever, want, c.isForever)
		}
	}
}
