package retention

import (
	"testing"
	"time"
)

func getStart() time.Time { return time.Date(2026, 12, 24, 8, 40, 0, 0, time.UTC) }

func TestARunIsSettledAfterTwoMinutesOfChecks(t *testing.T) {
	cases := map[string]struct {
		checks []time.Duration
		want   bool
	}{
		"first check":  {checks: []time.Duration{0}, want: false},
		"one minute":   {checks: []time.Duration{0, time.Minute}, want: false},
		"two minutes":  {checks: []time.Duration{0, time.Minute, 2 * time.Minute}, want: true},
		"after a stop": {checks: []time.Duration{0, 2 * time.Minute, 8 * time.Minute}, want: false},
		"5 min pause":  {checks: []time.Duration{0, 5 * time.Minute}, want: true},
		"over 5 min":   {checks: []time.Duration{0, 5*time.Minute + time.Nanosecond}, want: false},
		"same moment":  {checks: []time.Duration{0, 2 * time.Minute, 2 * time.Minute}, want: true},
		"clock back":   {checks: []time.Duration{0, 4 * time.Minute, 4*time.Minute - time.Nanosecond}, want: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var run Run
			for _, at := range tc.checks {
				run = run.AddCheck(getStart().Add(at))
			}
			if got := run.IsSettled(); got != tc.want {
				t.Errorf("settled: %t, want %t, %+v", got, tc.want, run)
			}
		})
	}
}

func TestTheFirstCheckStartsARunAtAnyClockReading(t *testing.T) {
	// A clock this close to the zero time leaves no long pause after the check that never happened.
	now := time.Time{}.Add(3 * time.Minute)
	if (Run{}).AddCheck(now).IsSettled() {
		t.Error("settled at the first check")
	}
}
