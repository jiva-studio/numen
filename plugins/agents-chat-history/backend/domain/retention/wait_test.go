package retention

import (
	"testing"
	"time"
)

func getStart() time.Time { return time.Date(2026, 12, 24, 8, 40, 0, 0, time.UTC) }

func TestAWaitIsOverAfterADayOfChecks(t *testing.T) {
	cases := map[string]struct {
		checks []time.Duration
		want   bool
	}{
		"first check":               {checks: []time.Duration{0}, want: false},
		"less than a day":           {checks: []time.Duration{0, 24*time.Hour - time.Second}, want: false},
		"a day":                     {checks: []time.Duration{0, 24 * time.Hour}, want: true},
		"a later hour the next day": {checks: []time.Duration{0, 27 * time.Hour}, want: true},
		"two days away":             {checks: []time.Duration{0, 48 * time.Hour}, want: true},
		"more than two days away":   {checks: []time.Duration{0, 48*time.Hour + time.Second}, want: false},
		"a day after the absence":   {checks: []time.Duration{0, 100 * time.Hour, 124 * time.Hour}, want: true},
		"a clock moved back":        {checks: []time.Duration{0, -time.Hour, 23*time.Hour - time.Second}, want: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var wait Wait
			var now time.Time
			for _, at := range tc.checks {
				now = getStart().Add(at)
				wait = wait.AddCheck(now)
			}
			if got := wait.IsOver(now); got != tc.want {
				t.Errorf("over: %t, want %t, %+v", got, tc.want, wait)
			}
		})
	}
}

func TestAWaitChangesOnceAnHour(t *testing.T) {
	wait := Wait{}.AddCheck(getStart())
	if got := wait.AddCheck(getStart().Add(time.Hour - time.Second)); got != wait {
		t.Errorf("within the hour: %+v", got)
	}
	if got := wait.AddCheck(getStart().Add(time.Hour)); got == wait || !got.FoundAt.Equal(wait.FoundAt) {
		t.Errorf("after an hour: %+v", got)
	}
}

func TestARunIsSettledAfterTwoMinutesOfChecks(t *testing.T) {
	cases := map[string]struct {
		checks []time.Duration
		want   bool
	}{
		"first check":  {checks: []time.Duration{0}, want: false},
		"one minute":   {checks: []time.Duration{0, time.Minute}, want: false},
		"two minutes":  {checks: []time.Duration{0, time.Minute, 2 * time.Minute}, want: true},
		"after a stop": {checks: []time.Duration{0, 2 * time.Minute, 8 * time.Minute}, want: false},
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
