package eventbus

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type stubClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *stubClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stubClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type stubTrigger struct {
	mu     sync.Mutex
	events []string
	err    error
}

func (s *stubTrigger) TriggerEvent(_ context.Context, event string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
	return nil, s.err
}

func TestEventBusDefaultsSubscribeUnsubscribeAndErrors(t *testing.T) {
	clk := &stubClock{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	trig := &stubTrigger{err: errors.New("trigger failed")}

	// Zero/negative delays take defaults (50ms, 250ms).
	bus := New(trig, clk, 0, 0, nil)
	if bus.debounceDelay != 50*time.Millisecond || bus.throttleInterval != 250*time.Millisecond {
		t.Errorf("defaults = (%v, %v), want (50ms, 250ms)", bus.debounceDelay, bus.throttleInterval)
	}

	// Empty event is ignored.
	bus.Publish("")
	if len(bus.pending) != 0 {
		t.Errorf("empty event queued: %v", bus.pending)
	}

	// Prefix, wildcard "*", and "" subscribers + unsubscribe removes empty prefix entry.
	var mu sync.Mutex
	var got []string
	unsubExact := bus.Subscribe("onTyping", func(_ context.Context, ev string) error {
		mu.Lock()
		got = append(got, "prefix:"+ev)
		mu.Unlock()
		return errors.New("handler failed")
	})
	unsubStar := bus.Subscribe("*", func(_ context.Context, ev string) error {
		mu.Lock()
		got = append(got, "star:"+ev)
		mu.Unlock()
		return nil
	})
	unsubAll := bus.Subscribe("", func(_ context.Context, ev string) error {
		mu.Lock()
		got = append(got, "all:"+ev)
		mu.Unlock()
		return nil
	})

	// onTyping:* coalesces under "onTyping" debounce key.
	bus.Publish("onTyping:a")
	clk.advance(10 * time.Millisecond)
	bus.Publish("onTyping:b")

	err := bus.Flush(t.Context())
	if err == nil {
		t.Fatal("Flush returned nil, want joined handler + trigger errors")
	}
	mu.Lock()
	if len(got) != 3 {
		t.Errorf("handlers received %v, want 3 entries for onTyping:b", got)
	}
	mu.Unlock()

	// Unsubscribe removes prefix from map when last handler is removed.
	unsubExact()
	unsubStar()
	unsubAll()
	if len(bus.subscribers) != 0 {
		t.Errorf("subscribers not cleaned up: %v", bus.subscribers)
	}

	// Close is idempotent and ignores subsequent Publish.
	if err := bus.Close(t.Context()); err != nil {
		t.Errorf("first Close: %v", err)
	}
	if err := bus.Close(t.Context()); err != nil {
		t.Errorf("second Close: %v", err)
	}
	bus.Publish("afterClose")
	if len(bus.pending) != 0 {
		t.Errorf("Publish after Close queued event: %v", bus.pending)
	}
}

func TestEventBusThrottleAndAsyncErrorReporting(t *testing.T) {
	clk := &stubClock{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	errCh := make(chan error, 1)
	trig := &stubTrigger{err: errors.New("async boom")}
	bus := New(trig, clk, 100*time.Millisecond, 50*time.Millisecond, func(err error) {
		errCh <- err
	})

	bus.Publish("onSave")
	clk.advance(50 * time.Millisecond) // elapsed >= throttleInterval triggers immediate async dispatch
	bus.Publish("onSave")

	select {
	case err := <-errCh:
		if err == nil || err.Error() != "async boom" {
			t.Errorf("reported error = %v, want async boom", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for throttled async error")
	}

	if err := bus.Close(t.Context()); err != nil {
		t.Errorf("Close: %v", err)
	}
}
