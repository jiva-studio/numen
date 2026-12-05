package transfer

import (
	"testing"
	"time"
)

func TestGetRetryWaitDoublesFromAMinuteUpToHalfAnHour(t *testing.T) {
	t.Parallel()
	waits := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute}
	for failure := 1; failure <= 65; failure++ {
		want := 30 * time.Minute
		if failure <= len(waits) {
			want = waits[failure-1]
		}
		if got := GetRetryWait(failure); got != want {
			t.Errorf("wait after failure %d = %v, want %v", failure, got, want)
		}
	}
}
