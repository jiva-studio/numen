package relay_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/relay"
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
