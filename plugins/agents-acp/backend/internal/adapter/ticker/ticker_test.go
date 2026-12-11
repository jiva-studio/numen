package ticker

import (
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestTheFunctionRunsEachPeriodUntilStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32
		reached := make(chan struct{})
		errLate := errors.New("the beds were not watered")
		stop := Start(time.Millisecond, func() error {
			switch runs.Add(1) {
			case 2:
				return errLate
			case 3:
				close(reached)
			}
			return nil
		})
		<-reached
		err := stop()
		after := runs.Load()
		synctest.Wait()

		if runs.Load() != after {
			t.Errorf("the function ran %d times after the stop", runs.Load()-after)
		}
		if !errors.Is(err, errLate) || !errors.Is(stop(), errLate) {
			t.Errorf("stop = %v, want the error of the last call that failed", err)
		}

		entered := make(chan struct{})
		release := make(chan struct{})
		errInFlight := errors.New("in-flight tick failed")
		var once atomic.Int32
		stopInFlight := Start(time.Millisecond, func() error {
			if once.Add(1) == 1 {
				close(entered)
			}
			<-release
			return errInFlight
		})
		<-entered
		stopped := make(chan error, 1)
		go func() {
			stopped <- stopInFlight()
		}()
		synctest.Wait()
		close(release)
		if got := <-stopped; !errors.Is(got, errInFlight) {
			t.Errorf("stopInFlight() = %v, want %v", got, errInFlight)
		}
	})
}
