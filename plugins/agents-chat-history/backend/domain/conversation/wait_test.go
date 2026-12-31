package conversation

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

func TestAddCheckRestartsAnEmptyOrBackwardWait(t *testing.T) {
	start := getStart()
	for _, test := range []struct {
		name string
		wait Wait
		now  time.Time
	}{
		{"missing found date", Wait{SeenAt: start}, start.Add(time.Minute)},
		{"clock moved back one nanosecond", Wait{FoundAt: start, SeenAt: start}, start.Add(-time.Nanosecond)},
	} {
		t.Run(test.name, func(t *testing.T) {
			want := Wait{FoundAt: test.now, SeenAt: test.now}
			if got := test.wait.AddCheck(test.now); got != want {
				t.Errorf("AddCheck() = %+v, want %+v", got, want)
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
