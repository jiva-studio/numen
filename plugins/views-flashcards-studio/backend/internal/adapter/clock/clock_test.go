package clock_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
)

func TestTickerSendsAfterEachIntervalUntilItIsStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ticker := clock.Tickers{}.CreateTicker(time.Hour)
		ticker.Reset(time.Minute)

		start := time.Now()
		<-ticker.GetChannel()
		if got := time.Since(start); got != time.Minute {
			t.Errorf("the ticker sent after %v, want the interval of the reset", got)
		}

		ticker.Stop()
		select {
		case <-ticker.GetChannel():
			t.Error("the ticker sent after the stop")
		case <-time.After(time.Hour):
		}
	})
}
