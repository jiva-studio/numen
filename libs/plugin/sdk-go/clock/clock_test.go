package clock_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
)

func TestSystemReadsMachineTime(t *testing.T) {
	var system clock.System
	first := system.Now()
	second := system.Now()
	if second.Before(first) {
		t.Fatalf("second reading %v precedes first %v", second, first)
	}
	if first.Year() < 2025 {
		t.Fatalf("reading %v is not machine time", first)
	}
}

func TestSystemSchedulesAFunctionAndStopsIt(t *testing.T) {
	var system clock.System
	ran := make(chan struct{})
	system.Schedule(time.Millisecond, func() { close(ran) })
	<-ran
	if stop := system.Schedule(time.Hour, func() {}); !stop() {
		t.Fatal("stop of a timer that had not fired reported that it did not prevent the run")
	}
	<-system.StartTimer(time.Millisecond)
}
