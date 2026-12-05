//go:build numen_debug

package mockembedder

import (
	"testing"
	"time"
)

func TestTheOpeningWaitsForTheMillisecondsTheVariableHolds(t *testing.T) {
	for value, want := range map[string]time.Duration{"": 0, "bad": 0, "0": 0, "-1": 0, "200": 200 * time.Millisecond} {
		if got := getOpenHold(value); got != want {
			t.Errorf("getOpenHold(%q) = %v, want %v", value, got, want)
		}
	}
}
