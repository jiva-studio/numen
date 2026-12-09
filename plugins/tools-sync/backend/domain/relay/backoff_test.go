package relay_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/relay"
)

func pickHighest(limit time.Duration) time.Duration { return limit }

func TestBackoff_Next_FailuresInARow_DoubleUpToTenSeconds(t *testing.T) {
	var backoff relay.Backoff
	var got []time.Duration
	for range 7 {
		got = append(got, backoff.Next(0, pickHighest))
	}

	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 10 * time.Second, 10 * time.Second, 10 * time.Second}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("waits = %v, want %v", got, want)
		}
	}
}

func TestBackoff_Next_PicksFromTheUpperHalf(t *testing.T) {
	var backoff relay.Backoff
	backoff.Next(0, pickHighest)

	if got := backoff.Next(0, func(time.Duration) time.Duration { return 0 }); got != time.Second {
		t.Errorf("wait = %v, want 1s, the lower end of the upper half of 2s", got)
	}
}

func TestBackoff_Next_ServerNamedALongerWait_WaitsThatLong(t *testing.T) {
	var backoff relay.Backoff

	if got := backoff.Next(time.Minute, pickHighest); got != time.Minute {
		t.Errorf("wait = %v, want the minute the server named", got)
	}
}

func TestBackoff_Reset_StartsAgainFromASecond(t *testing.T) {
	var backoff relay.Backoff
	for range 4 {
		backoff.Next(0, pickHighest)
	}

	backoff.Reset()

	if got := backoff.Next(0, pickHighest); got != time.Second {
		t.Errorf("wait = %v, want 1s after a reset", got)
	}
}

func TestPickFrom_ReturnsADurationUpToTheLimitFromTheRandomBytes(t *testing.T) {
	t.Parallel()
	limit := 3 * time.Second

	zero := relay.PickFrom(bytes.NewReader(make([]byte, 7)))(limit)
	drawn := relay.PickFrom(bytes.NewReader([]byte{0, 0, 0, 0, 0, 0, 7}))(limit)
	failed := relay.PickFrom(bytes.NewReader(nil))(limit)

	if zero != 0 || drawn != 7 || failed != limit {
		t.Errorf("picks = %v, %v, %v, want 0, 7ns and the limit for a read that fails", zero, drawn, failed)
	}
}
