package providerbridge_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/providerbridge"
)

// A refresh still running when the host stops is canceled, and Stop returns only once it has ended, so it touches
// no file of the host after the stop.
func TestStopCancelsARunningRefreshAndWaitsForItToEnd(t *testing.T) {
	background := providerbridge.NewBackground()
	started := make(chan struct{})
	var seen error
	isEnded := false
	background.RunRefresh(func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		seen = ctx.Err()
		isEnded = true
	})
	<-started

	background.Stop()

	if !isEnded || !errors.Is(seen, context.Canceled) {
		t.Fatalf("Stop returned with the refresh ended %t and its context at %v, want an ended, canceled refresh", isEnded, seen)
	}
}

func TestARefreshAskedForAfterTheStopDoesNotRun(t *testing.T) {
	background := providerbridge.NewBackground()
	background.Stop()
	isRun := false

	background.RunRefresh(func(context.Context) { isRun = true })
	background.Stop()

	if isRun {
		t.Error("a refresh asked for after the stop ran")
	}
}
