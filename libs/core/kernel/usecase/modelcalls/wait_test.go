package modelcalls_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls"
)

type timers struct {
	asked []time.Duration
	fire  chan time.Time
}

func newTimers() *timers { return &timers{fire: make(chan time.Time, 1)} }

func (t *timers) after(d time.Duration) <-chan time.Time {
	t.asked = append(t.asked, d)
	return t.fire
}

func TestAWaitOfZeroOrLessReturnsAtOnceWithoutATimer(t *testing.T) {
	for _, d := range []time.Duration{0, -time.Second} {
		clock := newTimers()

		err := modelcalls.NewWait(clock.after)(t.Context(), d)

		if err != nil || len(clock.asked) != 0 {
			t.Errorf("Wait(%v) = %v after timers %v, want nil and no timer", d, err, clock.asked)
		}
	}
}

func TestAWaitOfZeroOnAnEndedContextReturnsItsError(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := modelcalls.NewWait(newTimers().after)(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestAPositiveWaitEndsWhenItsTimerFires(t *testing.T) {
	for _, d := range []time.Duration{time.Nanosecond, time.Minute} {
		clock := newTimers()
		clock.fire <- time.Time{}

		err := modelcalls.NewWait(clock.after)(t.Context(), d)

		if err != nil || !slices.Equal(clock.asked, []time.Duration{d}) {
			t.Errorf("Wait(%v) = %v after timers %v, want nil after one timer of %v", d, err, clock.asked, d)
		}
	}
}

func TestAWaitEndsWithTheErrorOfItsContextBeforeItsTimer(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := modelcalls.NewWait(newTimers().after)(ctx, time.Minute); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
