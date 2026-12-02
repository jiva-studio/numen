package pull

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

func getExpectedRetryWait(failure int) time.Duration {
	waits := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute}
	if failure <= len(waits) {
		return waits[failure-1]
	}
	return 30 * time.Minute
}

func TestRetriesWaitAfterEachFailure(t *testing.T) {
	t.Parallel()
	retries := NewRetries()
	key := retryKey{vault: domain.VaultID("vault-1"), file: "notes/plan.md"}
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	for failure := 1; failure <= 65; failure++ {
		retries.fail(key, "rev-1", now)
		want := getExpectedRetryWait(failure)
		if got := retries.held[key].until.Sub(now); got != want {
			t.Errorf("wait after failure %d = %v, want %v", failure, got, want)
		}
		if !retries.isWaiting(key, "rev-1", now.Add(want-time.Nanosecond)) {
			t.Errorf("after failure %d the file is not waiting just before %v", failure, want)
		}
		if retries.isWaiting(key, "rev-1", now.Add(want)) {
			t.Errorf("after failure %d the file is still waiting at %v", failure, want)
		}
	}
}

func TestRetriesNewRevisionAfterManyFailures(t *testing.T) {
	t.Parallel()
	retries := NewRetries()
	key := retryKey{vault: domain.VaultID("vault-1"), file: "notes/plan.md"}
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	for range 65 {
		retries.fail(key, "rev-1", now)
	}
	if retries.isWaiting(key, "rev-2", now) {
		t.Fatal("a new revision waits after 65 failures of the old one")
	}
	retries.fail(key, "rev-2", now)
	if got := retries.held[key].until.Sub(now); got != time.Minute {
		t.Errorf("wait after the first failure of a new revision = %v, want %v", got, time.Minute)
	}
}
