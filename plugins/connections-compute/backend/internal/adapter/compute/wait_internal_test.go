package compute

import (
	"bufio"
	"context"
	"errors"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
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

type countedReads struct {
	body    io.Reader
	reads   atomic.Int32
	started chan struct{}
	once    sync.Once
}

func (c *countedReads) Read(p []byte) (int, error) {
	c.reads.Add(1)
	c.once.Do(func() { close(c.started) })
	return c.body.Read(p)
}

func TestAServerSilentBeforeItsFirstByteGetsOneReadOfItsBody(t *testing.T) {
	for name, isCanceled := range map[string]bool{"silence": false, "cancel": true} {
		pending, writer := io.Pipe()
		t.Cleanup(func() {
			if err := writer.Close(); err != nil {
				t.Error(err)
			}
		})
		body := &countedReads{body: pending, started: make(chan struct{})}
		ctx, cancel := context.WithCancel(t.Context())
		if isCanceled {
			go func() {
				<-body.started
				cancel()
			}()
		}

		_, err := readChatStream(ctx, bufio.NewReader(body), 250*time.Millisecond, (&frames{}).take)
		cancel()

		if err == nil || body.reads.Load() != 1 {
			t.Errorf("%s: err = %v after %d reads of the body, want the end after one read", name, err, body.reads.Load())
		}
	}
}
