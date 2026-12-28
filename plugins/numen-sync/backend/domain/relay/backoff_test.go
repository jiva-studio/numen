package relay_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/relay"
)

func pickHighest(limit time.Duration) time.Duration { return limit }

func TestNewBackoff_DoublesFromASecondUpToTenSeconds(t *testing.T) {
	backoff := relay.NewBackoff()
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
