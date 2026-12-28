package eventbus

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func getRealClock() Clock { return testsupport.GetMachine() }

func TestEventBusThrottle(t *testing.T) {
	clk := testsupport.NewClock()
	bus := New(nil, clk, 40*time.Millisecond, 100*time.Millisecond, nil)
	defer func() {
		if err := bus.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()

	var count atomic.Int32
	delivered := make(chan struct{}, 10)
	unsub := bus.Subscribe("onVaultModify", func(_ context.Context, _ string) error {
		count.Add(1)
		delivered <- struct{}{}
		return nil
	})
	defer unsub()

	for range 25 {
		bus.Publish("onVaultModify")
		clk.Advance(10 * time.Millisecond)
	}

	clk.Advance(80 * time.Millisecond)

	for range 2 {
		select {
		case <-delivered:
		case <-time.After(2 * time.Second):
			t.Fatalf("expected at least 2 throttled calls, got %d", count.Load())
		}
	}
}

func TestEventBusNonBlocking(t *testing.T) {
	bus := New(nil, getRealClock(), 50*time.Millisecond, 200*time.Millisecond, nil)
	defer func() {
		if err := bus.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()

	start := getRealClock().Now()
	for range 100 {
		bus.Publish("onTyping")
	}
	elapsed := getRealClock().Now().Sub(start)

	if elapsed > 50*time.Millisecond {
		t.Fatalf("Publish blocked the caller for %v", elapsed)
	}
}

func TestEventBusFlush(t *testing.T) {
	bus := New(nil, getRealClock(), 500*time.Millisecond, 1000*time.Millisecond, nil)
	defer func() {
		if err := bus.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()

	var wg sync.WaitGroup
	wg.Add(1)

	var received string
	unsub := bus.Subscribe("onIndexChanged", func(_ context.Context, event string) error {
		received = event
		wg.Done()
		return nil
	})
	defer unsub()

	bus.Publish("onIndexChanged:v-1")
	if err := bus.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}

	wg.Wait()

	if received != "onIndexChanged:v-1" {
		t.Fatalf("got %q, want onIndexChanged:v-1", received)
	}
}

func TestEventBusUnsubscribe(t *testing.T) {
	bus := New(nil, getRealClock(), 10*time.Millisecond, 50*time.Millisecond, nil)
	defer func() {
		if err := bus.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()

	var count atomic.Int32
	unsub := bus.Subscribe("testEvent", func(_ context.Context, _ string) error {
		count.Add(1)
		return nil
	})

	bus.Publish("testEvent:1")
	if err := bus.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := count.Load(); got != 1 {
		t.Fatalf("expected 1 call before unsubscribe, got %d", got)
	}

	unsub()

	bus.Publish("testEvent:2")
	if err := bus.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := count.Load(); got != 1 {
		t.Fatalf("expected 1 call after unsubscribe, got %d", got)
	}
}

// Typing events all fall under one key, so only the last of them is delivered.
func TestEventBusDebouncesTypingEvents(t *testing.T) {
	bus := New(nil, getRealClock(), 500*time.Millisecond, 1000*time.Millisecond, nil)
	defer func() {
		if err := bus.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()

	var received []string
	var mu sync.Mutex
	unsub := bus.Subscribe("onTyping", func(_ context.Context, event string) error {
		mu.Lock()
		received = append(received, event)
		mu.Unlock()
		return nil
	})
	defer unsub()

	events := []string{"onTyping:a.md", "onTyping:b.md"}
	for _, event := range events {
		bus.Publish(event)
	}
	if err := bus.Flush(t.Context()); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if last := events[len(events)-1]; len(received) != 1 || received[0] != last {
		t.Fatalf("expected last event %s, got %v", last, received)
	}
}

// A delivery that fails after Publish returned is reported, and Flush returns the failure of the delivery it runs.
func TestEventBusReportsTheFailureOfADelivery(t *testing.T) {
	failure := errors.New("the plugin refused the event")
	reported := make(chan error, 1)
	bus := New(nil, getRealClock(), 10*time.Millisecond, 50*time.Millisecond, func(err error) {
		select {
		case reported <- err:
		default:
		}
	})
	defer func() {
		if err := bus.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	unsub := bus.Subscribe("failing", func(context.Context, string) error { return failure })
	defer unsub()

	bus.Publish("failing:first")
	select {
	case err := <-reported:
		if !errors.Is(err, failure) {
			t.Errorf("reported %v, want %v", err, failure)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the failed delivery was not reported")
	}

	bus.Publish("failing:second")
	if err := bus.Flush(t.Context()); !errors.Is(err, failure) {
		t.Errorf("Flush returned %v, want %v", err, failure)
	}
}

func TestClosingTheBusReportsAFailedLastDeliveryOnceAndSucceeds(t *testing.T) {
	failure := errors.New("the listener refused the event")
	var reported []error
	bus := New(nil, testsupport.NewClock(), 50*time.Millisecond, 200*time.Millisecond, func(err error) { reported = append(reported, err) })
	defer bus.Subscribe("onSave", func(context.Context, string) error { return failure })()
	bus.Publish("onSave")

	if err := bus.Close(t.Context()); err != nil {
		t.Errorf("Close returned %v, want nil: the bus ended", err)
	}
	if len(reported) != 1 || !errors.Is(reported[0], failure) {
		t.Errorf("reported %v, want %v once", reported, failure)
	}
}

func TestEventBusThrottleBurstStartsOneDispatch(t *testing.T) {
	prev := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(prev)

	clk := testsupport.NewClock()
	bus := New(nil, clk, 100*time.Millisecond, 50*time.Millisecond, nil)
	defer func() {
		if err := bus.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()

	delivered := make(chan string, 2)
	unsub := bus.Subscribe("onSave", func(_ context.Context, event string) error {
		delivered <- event
		return nil
	})
	defer unsub()

	bus.Publish("onSave")
	clk.Advance(50 * time.Millisecond)

	before := runtime.NumGoroutine()
	for range 200 {
		bus.Publish("onSave")
	}
	spawned := runtime.NumGoroutine() - before
	if spawned > 1 {
		t.Fatalf("throttled burst spawned %d goroutines, want at most 1", spawned)
	}

	select {
	case got := <-delivered:
		if got != "onSave" {
			t.Fatalf("delivered = %q, want onSave", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("throttled burst did not dispatch before Close")
	}
}

func TestEventBusSchedulesDelayThroughClock(t *testing.T) {
	clk := testsupport.NewClock()
	bus := New(nil, clk, 50*time.Millisecond, 200*time.Millisecond, nil)
	defer func() {
		if err := bus.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()

	var mu sync.Mutex
	var received []string
	unsub := bus.Subscribe("onTyping", func(_ context.Context, event string) error {
		mu.Lock()
		received = append(received, event)
		mu.Unlock()
		return nil
	})
	defer unsub()

	bus.Publish("onTyping:first")
	clk.Advance(30 * time.Millisecond)
	mu.Lock()
	if len(received) != 0 {
		t.Fatalf("delivered before debounce delay: %v", received)
	}
	mu.Unlock()

	bus.Publish("onTyping:second")
	clk.Advance(30 * time.Millisecond)
	mu.Lock()
	if len(received) != 0 {
		t.Fatalf("delivered before reset debounce delay: %v", received)
	}
	mu.Unlock()

	clk.Advance(20 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 || received[0] != "onTyping:second" {
		t.Fatalf("received = %v, want [onTyping:second]", received)
	}
}

func TestClosingTheEventBusWaitsForDispatchesInFlight(t *testing.T) {
	clk := testsupport.NewClock()
	bus := New(nil, clk, time.Millisecond, 10*time.Millisecond, nil)
	entered := make(chan struct{})
	release := make(chan struct{})
	bus.Subscribe("onSlow", func(_ context.Context, _ string) error {
		close(entered)
		<-release
		return nil
	})

	bus.Publish("onSlow")
	advanced := make(chan struct{})
	go func() {
		defer close(advanced)
		clk.Advance(time.Millisecond)
	}()
	<-entered

	closed := make(chan error, 1)
	go func() { closed <- bus.Close(t.Context()) }()

	select {
	case err := <-closed:
		t.Fatalf("Close returned while a dispatch was in flight: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-closed; err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	<-advanced
}

func TestEventBusCloseCancelsInFlightDispatch(t *testing.T) {
	clk := testsupport.NewClock()
	reported := make(chan error, 1)
	bus := New(nil, clk, 50*time.Millisecond, 200*time.Millisecond, func(err error) {
		reported <- err
	})

	entered := make(chan struct{})
	handlerErr := make(chan error, 1)
	unsub := bus.Subscribe("onSlow", func(ctx context.Context, _ string) error {
		close(entered)
		select {
		case <-ctx.Done():
			handlerErr <- ctx.Err()
			return ctx.Err()
		case <-time.After(2 * time.Second):
			handlerErr <- errors.New("dispatch context was not canceled on Close")
			return nil
		}
	})
	defer unsub()

	bus.Publish("onSlow")
	advanced := make(chan struct{})
	go func() {
		defer close(advanced)
		clk.Advance(50 * time.Millisecond)
	}()
	<-entered

	if err := bus.Close(t.Context()); err != nil {
		t.Fatalf("Close returned %v, want nil", err)
	}
	<-advanced

	if err := <-handlerErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("handler ctx.Err() = %v, want context.Canceled", err)
	}
	select {
	case err := <-reported:
		t.Fatalf("shutdown cancellation was reported as error: %v", err)
	default:
	}
}

func TestEventBusClosePreservesUnrelatedDeliveryErrors(t *testing.T) {
	clk := testsupport.NewClock()
	failure := errors.New("handler failed during shutdown")
	reported := make(chan error, 1)
	bus := New(nil, clk, 50*time.Millisecond, 200*time.Millisecond, func(err error) {
		reported <- err
	})

	entered := make(chan struct{})
	unsub := bus.Subscribe("onSlow", func(ctx context.Context, _ string) error {
		close(entered)
		<-ctx.Done()
		return fmt.Errorf("saving: %w", errors.Join(ctx.Err(), failure))
	})
	defer unsub()

	bus.Publish("onSlow")
	advanced := make(chan struct{})
	go func() {
		defer close(advanced)
		clk.Advance(50 * time.Millisecond)
	}()
	<-entered

	if err := bus.Close(t.Context()); err != nil {
		t.Fatalf("Close returned %v, want nil", err)
	}
	<-advanced

	select {
	case err := <-reported:
		if !errors.Is(err, failure) {
			t.Fatalf("reported = %v, want %v", err, failure)
		}
		if errors.Is(err, context.Canceled) {
			t.Fatalf("reported = %v, shutdown cancellation should be filtered out", err)
		}
	default:
		t.Fatal("unrelated delivery failure during shutdown was not reported")
	}
}

func TestEventBusClosePreservesEarlierCancelAndSuppressesCause(t *testing.T) {
	clk := testsupport.NewClock()
	reported := make(chan error, 1)
	bus := New(nil, clk, 50*time.Millisecond, 200*time.Millisecond, func(err error) {
		reported <- err
	})

	priorErr := fmt.Errorf("upstream call: %w", context.Canceled)
	enteredSecond := make(chan struct{})
	unsubFirst := bus.Subscribe("onMixed", func(_ context.Context, _ string) error {
		return priorErr
	})
	defer unsubFirst()
	unsubSecond := bus.Subscribe("onMixed", func(ctx context.Context, _ string) error {
		close(enteredSecond)
		<-ctx.Done()
		return context.Cause(ctx)
	})
	defer unsubSecond()

	bus.Publish("onMixed")
	advanced := make(chan struct{})
	go func() {
		defer close(advanced)
		clk.Advance(50 * time.Millisecond)
	}()
	<-enteredSecond

	if err := bus.Close(t.Context()); err != nil {
		t.Fatalf("Close returned %v, want nil", err)
	}
	<-advanced

	select {
	case err := <-reported:
		if !errors.Is(err, priorErr) {
			t.Fatalf("reported = %v, want %v", err, priorErr)
		}
		if errors.Is(err, errBusClosed) {
			t.Fatalf("reported = %v, shutdown cause should be suppressed", err)
		}
	default:
		t.Fatal("cancellation before shutdown was dropped")
	}
}

func TestEventBusCloseSkipsRemainingHandlersAfterCancel(t *testing.T) {
	clk := testsupport.NewClock()
	bus := New(nil, clk, 50*time.Millisecond, 200*time.Millisecond, nil)

	entered := make(chan struct{})
	var secondCalled atomic.Bool
	unsubFirst := bus.Subscribe("onOrdered", func(ctx context.Context, _ string) error {
		close(entered)
		<-ctx.Done()
		return ctx.Err()
	})
	defer unsubFirst()
	unsubSecond := bus.Subscribe("onOrdered", func(_ context.Context, _ string) error {
		secondCalled.Store(true)
		return nil
	})
	defer unsubSecond()

	bus.Publish("onOrdered")
	advanced := make(chan struct{})
	go func() {
		defer close(advanced)
		clk.Advance(50 * time.Millisecond)
	}()
	<-entered

	if err := bus.Close(t.Context()); err != nil {
		t.Fatalf("Close returned %v, want nil", err)
	}
	<-advanced

	if secondCalled.Load() {
		t.Fatal("second handler started after dispatch context was canceled by Close")
	}
}

func TestABusWithoutDelaysUsesTheDefaults(t *testing.T) {
	bus := New(nil, testsupport.NewClock(), 0, 0, nil)

	if bus.debounceDelay != 50*time.Millisecond || bus.throttleInterval != 250*time.Millisecond {
		t.Errorf("delays = %v, %v, want 50ms, 250ms", bus.debounceDelay, bus.throttleInterval)
	}
}

func TestAnEmptyEventIsNotQueued(t *testing.T) {
	bus := New(nil, testsupport.NewClock(), 0, 0, nil)

	bus.Publish("")

	if len(bus.pending) != 0 {
		t.Errorf("pending = %v, want nothing", bus.pending)
	}
}

func TestAnEventReachesThePrefixAndWildcardSubscribers(t *testing.T) {
	bus := New(nil, testsupport.NewClock(), 0, 0, nil)
	var received []string
	var unsubscribe []func()
	for _, prefix := range []string{"onTyping", "*", "", "onSave"} {
		unsubscribe = append(unsubscribe, bus.Subscribe(prefix, func(_ context.Context, event string) error {
			received = append(received, prefix+"<"+event)
			return nil
		}))
	}

	bus.Publish("onTyping:a")
	if err := bus.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}

	slices.Sort(received)
	if want := []string{"*<onTyping:a", "<onTyping:a", "onTyping<onTyping:a"}; !slices.Equal(received, want) {
		t.Errorf("received %q, want %q", received, want)
	}
	for _, end := range unsubscribe {
		end()
	}
	if len(bus.subscribers) != 0 {
		t.Errorf("subscribers = %v after every unsubscribe, want none", bus.subscribers)
	}
}

type failingTrigger struct{ err error }

func (f failingTrigger) TriggerEvent(context.Context, string) ([]string, error) { return nil, f.err }

func TestFlushJoinsTheErrorsOfTheHandlerAndTheTrigger(t *testing.T) {
	handlerErr, triggerErr := errors.New("handler failed"), errors.New("trigger failed")
	bus := New(failingTrigger{err: triggerErr}, testsupport.NewClock(), 0, 0, nil)
	defer bus.Subscribe("onSave", func(context.Context, string) error { return handlerErr })()

	bus.Publish("onSave")

	if err := bus.Flush(t.Context()); !errors.Is(err, handlerErr) || !errors.Is(err, triggerErr) {
		t.Errorf("Flush = %v, want both errors", err)
	}
}

func TestAClosedBusIgnoresPublishAndClosesAgain(t *testing.T) {
	bus := New(nil, testsupport.NewClock(), 0, 0, nil)
	for range 2 {
		if err := bus.Close(t.Context()); err != nil {
			t.Errorf("Close = %v, want nil", err)
		}
	}

	bus.Publish("onSave")

	if len(bus.pending) != 0 {
		t.Errorf("pending = %v, want nothing", bus.pending)
	}
}

func TestAFailedThrottledDeliveryIsReported(t *testing.T) {
	clk := testsupport.NewClock()
	failure := errors.New("trigger failed")
	reported := make(chan error, 1)
	bus := New(failingTrigger{err: failure}, clk, 100*time.Millisecond, 50*time.Millisecond, func(err error) { reported <- err })
	defer func() {
		if err := bus.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()

	bus.Publish("onSave")
	clk.Advance(50 * time.Millisecond)
	bus.Publish("onSave")

	select {
	case err := <-reported:
		if !errors.Is(err, failure) {
			t.Errorf("reported %v, want %v", err, failure)
		}
	case <-time.After(testsupport.Patience):
		t.Fatal("the failed delivery was not reported")
	}
}
