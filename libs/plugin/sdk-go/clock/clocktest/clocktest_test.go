package clocktest_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
)

func TestFakeReportsTheTimeItIsSetToUntilMoved(t *testing.T) {
	start := time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)
	fake := new(clocktest.Fake)
	fake.Set(start)
	if got := fake.Now(); !got.Equal(start) {
		t.Fatalf("Now() = %v, want %v", got, start)
	}
	if got := fake.Advance(time.Hour); !got.Equal(start.Add(time.Hour)) {
		t.Fatalf("Advance() = %v, want %v", got, start.Add(time.Hour))
	}
	later := start.Add(48 * time.Hour)
	fake.Set(later)
	if got := fake.Now(); !got.Equal(later) {
		t.Fatalf("Now() after Set = %v, want %v", got, later)
	}
}

func TestFakeFiresATimerOnlyOnceMovedPastItsEnd(t *testing.T) {
	fake := new(clocktest.Fake)
	fired := fake.StartTimer(time.Minute)
	fake.Advance(time.Minute - time.Second)
	select {
	case <-fired:
		t.Fatal("the timer fired before its end")
	default:
	}
	fake.Advance(time.Second)
	select {
	case <-fired:
	default:
		t.Fatal("the timer did not fire at its end")
	}
}

func TestFakeRunsAScheduledFunctionOnceAndNotAfterStop(t *testing.T) {
	fake := new(clocktest.Fake)
	runs := 0
	fake.Schedule(time.Minute, func() { runs++ })
	stop := fake.Schedule(time.Minute, func() { runs += 10 })
	if !stop() {
		t.Fatal("stop before the end reported that the run was not prevented")
	}
	fake.Advance(time.Hour)
	fake.Advance(time.Hour)
	if runs != 1 {
		t.Fatalf("runs = %d, want only the function that was not stopped, once", runs)
	}
	if stop() {
		t.Fatal("a second stop reported that it prevented the run")
	}
}
