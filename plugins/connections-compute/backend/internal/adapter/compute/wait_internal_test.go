package compute

import (
	"bufio"
	"context"
	"errors"
	"io"
	"runtime"
	"testing"
	"time"
)

func waitForGoroutines(t *testing.T, before int) {
	t.Helper()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for runtime.NumGoroutine() > before {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatalf("%d goroutines are running, there were %d before the wait", runtime.NumGoroutine(), before)
		}
	}
}

func TestAReadThatOutlastsItsWaitEndsOnceItReturns(t *testing.T) {
	release := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	before := runtime.NumGoroutine()

	got := awaitRead(ctx, readWait, func() string {
		<-release
		return "the late line"
	}, "silent")
	close(release)

	if got != "silent" {
		t.Errorf("awaitRead = %q, want silent", got)
	}
	waitForGoroutines(t, before)
}

func TestAFirstByteThatOutlastsItsWaitEndsTheReadOnceItArrives(t *testing.T) {
	pending, writer := io.Pipe()
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	before := runtime.NumGoroutine()

	_, err := awaitFirstByte(ctx, bufio.NewReader(pending), readWait)
	if _, writeErr := writer.Write([]byte("{")); writeErr != nil {
		t.Fatal(writeErr)
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("awaitFirstByte = %v, want the cancel", err)
	}
	waitForGoroutines(t, before)
}
