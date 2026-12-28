package retry_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/retry"
)

var errBusy = errors.New("the server is busy")

type stepClock struct {
	now     time.Time
	waits   []time.Duration
	waitErr error
}

func (c *stepClock) Now() time.Time { return c.now }

func (c *stepClock) Wait(_ context.Context, d time.Duration) error {
	c.now = c.now.Add(d)
	c.waits = append(c.waits, d)
	return c.waitErr
}

type highestJitter struct{}

func (highestJitter) Pick(limit time.Duration) time.Duration { return limit }

func pickLowest(time.Duration) time.Duration { return 0 }

func newLoop(clock *stepClock) retry.Loop {
	return retry.Loop{Tries: 4, First: time.Second, Longest: 3 * time.Second, Clock: clock, Jitter: highestJitter{}}
}

func readTransient(error) (time.Duration, bool) { return 0, true }

func countTries(tries *int, failures ...error) func() error {
	return func() error {
		*tries++
		if *tries > len(failures) {
			return nil
		}
		return failures[*tries-1]
	}
}

func TestBackoff_DoublesUpToTheLongestAndPicksFromTheUpperHalf(t *testing.T) {
	t.Parallel()
	highest := retry.Backoff{First: time.Second, Longest: 3 * time.Second}
	lowest := highest

	for i, want := range []time.Duration{time.Second, 2 * time.Second, 3 * time.Second, 3 * time.Second} {
		if got := highest.Next(0, highestJitter{}.Pick); got != want {
			t.Errorf("longest pause %d = %v, want %v", i, got, want)
		}
		if got := lowest.Next(0, pickLowest); got != want/2 {
			t.Errorf("shortest pause %d = %v, want %v", i, got, want/2)
		}
	}
}

func TestBackoff_IsNeverShorterThanTheWaitTheServerNamed(t *testing.T) {
	t.Parallel()
	backoff := retry.Backoff{First: time.Second, Longest: 10 * time.Second}

	if got := backoff.Next(7*time.Second, highestJitter{}.Pick); got != 7*time.Second {
		t.Errorf("pause = %v, want the 7s the server named", got)
	}
	if got := backoff.Next(time.Second, highestJitter{}.Pick); got != 2*time.Second {
		t.Errorf("pause = %v, want 2s, longer than the server named", got)
	}
}

func TestBackoff_StartsAgainFromTheFirstPauseAfterAReset(t *testing.T) {
	t.Parallel()
	backoff := retry.Backoff{First: time.Second, Longest: 10 * time.Second}
	for range 3 {
		backoff.Next(0, highestJitter{}.Pick)
	}

	backoff.Reset()

	if got := backoff.Next(0, highestJitter{}.Pick); got != time.Second {
		t.Errorf("pause = %v, want 1s after a reset", got)
	}
}

func TestPickPause_PicksTheUpperHalfOfTheLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		limit     time.Duration
		pick      func(time.Duration) time.Duration
		wantLimit time.Duration
		want      time.Duration
	}{
		{limit: 10 * time.Second, pick: pickLowest, wantLimit: 5 * time.Second, want: 5 * time.Second},
		{limit: 10 * time.Second, pick: func(limit time.Duration) time.Duration { return limit / 2 }, wantLimit: 5 * time.Second, want: 7500 * time.Millisecond},
		{limit: 5, pick: highestJitter{}.Pick, wantLimit: 3, want: 5},
	} {
		var limit time.Duration
		got := retry.PickPause(tc.limit, 0, func(d time.Duration) time.Duration {
			limit = d
			return tc.pick(d)
		})
		if got != tc.want || limit != tc.wantLimit {
			t.Errorf("PickPause(%v) = %v from a pick up to %v, want %v up to %v", tc.limit, got, limit, tc.want, tc.wantLimit)
		}
	}
}

func TestLoop_RepeatsATransientFailureWithGrowingPauses(t *testing.T) {
	t.Parallel()
	clock, tries := &stepClock{now: time.Unix(0, 0)}, 0

	err := newLoop(clock).Do(t.Context(), time.Time{}, readTransient, countTries(&tries, errBusy, errBusy, errBusy))

	if want := []time.Duration{time.Second, 2 * time.Second, 3 * time.Second}; err != nil || tries != 4 || !slices.Equal(clock.waits, want) {
		t.Errorf("Do = %v after %d tries and waits %v, want success at try 4 after %v", err, tries, clock.waits, want)
	}
}

func TestLoop_ReturnsTheLastErrorAfterTheLastTry(t *testing.T) {
	t.Parallel()
	clock, tries, last := &stepClock{now: time.Unix(0, 0)}, 0, errors.New("the last failure")

	err := newLoop(clock).Do(t.Context(), time.Time{}, readTransient, countTries(&tries, errBusy, errBusy, errBusy, last))

	if !errors.Is(err, last) || tries != 4 || len(clock.waits) != 3 {
		t.Errorf("Do = %v after %d tries and %d waits, want the last failure after 4 tries and 3 waits", err, tries, len(clock.waits))
	}
}

func TestLoop_DoesNotRepeatAFailureThatIsNotTransient(t *testing.T) {
	t.Parallel()
	clock, tries := &stepClock{now: time.Unix(0, 0)}, 0

	err := newLoop(clock).Do(t.Context(), time.Time{}, func(error) (time.Duration, bool) { return 0, false }, countTries(&tries, errBusy))

	if !errors.Is(err, errBusy) || tries != 1 || len(clock.waits) != 0 {
		t.Errorf("Do = %v after %d tries and waits %v, want the failure after one try", err, tries, clock.waits)
	}
}

func TestLoop_WaitsAsLongAsTheServerNamed(t *testing.T) {
	t.Parallel()
	clock, tries := &stepClock{now: time.Unix(0, 0)}, 0

	err := newLoop(clock).Do(t.Context(), time.Time{}, func(error) (time.Duration, bool) { return 8 * time.Second, true }, countTries(&tries, errBusy))

	if err != nil || !slices.Equal(clock.waits, []time.Duration{8 * time.Second}) {
		t.Errorf("Do = %v after waits %v, want success after the 8s the server named", err, clock.waits)
	}
}

func TestLoop_StartsNoTryAtOrAfterTheLimitOfTheCall(t *testing.T) {
	t.Parallel()
	now := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		limit time.Duration
		tries int
	}{
		{name: "the pause ends at the limit", limit: time.Second, tries: 1},
		{name: "the pause ends before the limit", limit: time.Second + 1, tries: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithDeadline(t.Context(), now.Add(time.Hour))
			defer cancel()
			untilTries, deadlineTries := 0, 0

			untilErr := newLoop(&stepClock{now: now}).Do(ctx, now.Add(tc.limit), readTransient, countTries(&untilTries, errBusy, errBusy))
			deadlineErr := newLoop(&stepClock{now: now.Add(time.Hour - tc.limit)}).Do(ctx, time.Time{}, readTransient, countTries(&deadlineTries, errBusy, errBusy))

			if !errors.Is(untilErr, errBusy) || untilTries != tc.tries {
				t.Errorf("Do with until = %v after %d tries, want the failure after %d", untilErr, untilTries, tc.tries)
			}
			if !errors.Is(deadlineErr, errBusy) || deadlineTries != tc.tries {
				t.Errorf("Do with a deadline = %v after %d tries, want the failure after %d", deadlineErr, deadlineTries, tc.tries)
			}
		})
	}
}

func TestLoop_StopsOnceTheContextEnded(t *testing.T) {
	t.Parallel()
	clock, tries := &stepClock{now: time.Unix(0, 0)}, 0
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := newLoop(clock).Do(ctx, time.Time{}, readTransient, countTries(&tries, errBusy))

	if !errors.Is(err, errBusy) || tries != 1 || len(clock.waits) != 0 {
		t.Errorf("Do = %v after %d tries and waits %v, want the failure after one try and no wait", err, tries, clock.waits)
	}
}

func TestLoop_ReturnsTheFailureWithTheErrorOfAnInterruptedWait(t *testing.T) {
	t.Parallel()
	interrupted := errors.New("the wait was interrupted")
	clock, tries := &stepClock{now: time.Unix(0, 0), waitErr: interrupted}, 0

	err := newLoop(clock).Do(t.Context(), time.Time{}, readTransient, countTries(&tries, errBusy))

	if !errors.Is(err, errBusy) || !errors.Is(err, interrupted) || tries != 1 {
		t.Errorf("Do = %v after %d tries, want the failure joined with the interrupted wait after one try", err, tries)
	}
}
