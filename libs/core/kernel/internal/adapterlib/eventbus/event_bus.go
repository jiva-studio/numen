package eventbus

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// Handler handles a dispatched event string.
type Handler func(ctx context.Context, event string) error

// ErrorHandler receives asynchronous dispatch errors.
type ErrorHandler func(err error)

var errBusClosed = errors.New("event bus closed")

type eventState struct {
	cancel        func() bool
	firstSeen     time.Time
	lastSeen      time.Time
	event         string
	isDispatching bool
}

type pendingDelivery struct {
	event    string
	handlers []Handler
	host     Trigger
}

type activeDispatch struct {
	delivery pendingDelivery
	finish   func()
}

type subscriber struct {
	id      uint64
	handler Handler
}

// Clock gives the time the debounce and throttle windows are measured from and schedules delayed dispatches.
type Clock interface {
	Now() time.Time
	Schedule(d time.Duration, fn func()) func() bool
}

// Trigger delivers an event to the plugins that take it.
type Trigger interface {
	TriggerEvent(ctx context.Context, event string) ([]string, error)
}

// Bus debounces and throttles events sent to plugins to protect the UI main thread.
type Bus struct {
	mu               sync.Mutex
	host             Trigger
	debounceDelay    time.Duration
	throttleInterval time.Duration
	pending          map[string]*eventState
	subscribers      map[string][]subscriber
	nextSubID        uint64
	isClosed         bool
	inFlight         sync.WaitGroup
	nextDispatchID   uint64
	cancels          map[uint64]context.CancelCauseFunc
	clock            Clock
	errorHandler     ErrorHandler
}

// New creates a debouncing and throttling event bus. report receives the errors of the deliveries that run after
// Publish returned; a nil report drops them.
func New(host Trigger, clock Clock, debounceDelay, throttleInterval time.Duration, report ErrorHandler) *Bus {
	if debounceDelay <= 0 {
		debounceDelay = 50 * time.Millisecond
	}
	if throttleInterval <= 0 {
		throttleInterval = 250 * time.Millisecond
	}
	return &Bus{
		mu:               sync.Mutex{},
		host:             host,
		debounceDelay:    debounceDelay,
		throttleInterval: throttleInterval,
		pending:          make(map[string]*eventState),
		subscribers:      make(map[string][]subscriber),
		nextSubID:        0,
		isClosed:         false,
		inFlight:         sync.WaitGroup{},
		nextDispatchID:   0,
		cancels:          make(map[uint64]context.CancelCauseFunc),
		clock:            clock,
		errorHandler:     report,
	}
}

func (b *Bus) getNow() time.Time {
	return b.clock.Now()
}

func (b *Bus) scheduleDelay(d time.Duration, f func()) func() bool {
	return b.clock.Schedule(d, f)
}

func getDebounceKey(event string) string {
	if strings.HasPrefix(event, "onTyping") {
		return "onTyping"
	}
	return event
}

// Publish enqueues an event for debounced and throttled delivery without blocking the caller.
func (b *Bus) Publish(event string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.isClosed || event == "" {
		return
	}

	key := getDebounceKey(event)
	now := b.getNow()

	state, exists := b.pending[key]
	if !exists {
		state = &eventState{
			cancel:        nil,
			firstSeen:     now,
			lastSeen:      now,
			event:         event,
			isDispatching: false,
		}
		state.cancel = b.scheduleDelay(b.debounceDelay, func() {
			b.dispatchAsyncKey(key)
		})
		b.pending[key] = state
		return
	}

	state.event = event
	state.lastSeen = now
	if state.isDispatching {
		return
	}

	elapsed := now.Sub(state.firstSeen)
	if elapsed >= b.throttleInterval {
		if state.cancel != nil {
			state.cancel()
			state.cancel = nil
		}
		state.isDispatching = true
		go b.dispatchAsyncKey(key)
		return
	}

	remainingThrottle := b.throttleInterval - elapsed
	nextDelay := min(b.debounceDelay, remainingThrottle)

	if state.cancel != nil {
		state.cancel()
	}
	state.cancel = b.scheduleDelay(nextDelay, func() {
		b.dispatchAsyncKey(key)
	})
}

// Subscribe registers an event handler for events matching the specified prefix.
// The returned function unregisters the handler.
func (b *Bus) Subscribe(prefix string, handler Handler) func() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.nextSubID++
	subID := b.nextSubID
	b.subscribers[prefix] = append(b.subscribers[prefix], subscriber{
		id:      subID,
		handler: handler,
	})

	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		handlers := b.subscribers[prefix]
		for i, sub := range handlers {
			if sub.id == subID {
				b.subscribers[prefix] = append(handlers[:i], handlers[i+1:]...)
				if len(b.subscribers[prefix]) == 0 {
					delete(b.subscribers, prefix)
				}
				break
			}
		}
	}
}

// Flush dispatches all currently queued pending events immediately.
func (b *Bus) Flush(ctx context.Context) error {
	b.mu.Lock()
	keys := make([]string, 0, len(b.pending))
	for k := range b.pending {
		keys = append(keys, k)
	}
	b.mu.Unlock()

	var errs []error
	for _, k := range keys {
		if err := b.flushKey(ctx, k); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Close stops all pending timers, cancels in-flight async dispatches, and flushes queued events. A delivery that
// fails is reported, as during the run; the error returned is that the bus did not end within ctx.
func (b *Bus) Close(ctx context.Context) error {
	b.mu.Lock()
	if b.isClosed {
		b.mu.Unlock()
		return nil
	}
	b.isClosed = true
	cancels := make([]context.CancelCauseFunc, 0, len(b.cancels))
	for _, cancel := range b.cancels {
		cancels = append(cancels, cancel)
	}
	b.mu.Unlock()

	for _, cancel := range cancels {
		cancel(errBusClosed)
	}

	if err := b.Flush(ctx); err != nil {
		b.reportError(err)
	}

	drained := make(chan struct{})
	go func() {
		b.inFlight.Wait()
		close(drained)
	}()
	select {
	case <-drained:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for event dispatch: %w", ctx.Err())
	}
}

func (b *Bus) beginDispatch(key string) (context.Context, activeDispatch, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.isClosed {
		return nil, activeDispatch{}, false
	}
	delivery, ok := b.takePendingLocked(key)
	if !ok {
		return nil, activeDispatch{}, false
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	b.nextDispatchID++
	id := b.nextDispatchID
	b.cancels[id] = cancel
	b.inFlight.Add(1)
	finish := func() {
		b.mu.Lock()
		delete(b.cancels, id)
		b.mu.Unlock()
		cancel(nil)
		b.inFlight.Done()
	}
	return ctx, activeDispatch{delivery: delivery, finish: finish}, true
}

func (b *Bus) dispatchAsyncKey(key string) {
	ctx, dispatch, ok := b.beginDispatch(key)
	if !ok {
		return
	}
	defer dispatch.finish()
	if err := deliver(ctx, dispatch.delivery, func(err error) error {
		return filterShutdownError(ctx, err)
	}); err != nil {
		b.reportError(err)
	}
}

func (b *Bus) reportError(err error) {
	if b.errorHandler != nil {
		b.errorHandler(err)
	}
}

func (b *Bus) flushKey(ctx context.Context, key string) error {
	b.mu.Lock()
	delivery, ok := b.takePendingLocked(key)
	b.mu.Unlock()
	if !ok {
		return nil
	}
	return deliver(ctx, delivery, nil)
}

func (b *Bus) takePendingLocked(key string) (pendingDelivery, bool) {
	state, exists := b.pending[key]
	if !exists {
		return pendingDelivery{}, false
	}
	if state.cancel != nil {
		state.cancel()
		state.cancel = nil
	}
	event := state.event
	delete(b.pending, key)
	return pendingDelivery{
		event:    event,
		handlers: b.findMatchingHandlers(event),
		host:     b.host,
	}, true
}

func deliver(ctx context.Context, delivery pendingDelivery, mapErr func(error) error) error {
	var errs []error
	for _, h := range delivery.handlers {
		if ctx.Err() != nil {
			return errors.Join(errs...)
		}
		err := h(ctx, delivery.event)
		if mapErr != nil {
			err = mapErr(err)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}

	if delivery.host != nil && ctx.Err() == nil {
		_, err := delivery.host.TriggerEvent(plugindomain.WithBackground(ctx, plugindomain.WhoEvents), delivery.event)
		if mapErr != nil {
			err = mapErr(err)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

type joinedError interface {
	Unwrap() []error
}

func isShutdownCancel(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, errBusClosed)
}

func filterShutdownError(ctx context.Context, err error) error {
	if err == nil || !errors.Is(context.Cause(ctx), errBusClosed) {
		return err
	}
	if joined, ok := err.(joinedError); ok {
		var remaining []error
		for _, one := range joined.Unwrap() {
			if filtered := filterShutdownError(ctx, one); filtered != nil {
				remaining = append(remaining, filtered)
			}
		}
		return errors.Join(remaining...)
	}
	if wrapped := errors.Unwrap(err); wrapped != nil {
		if !isShutdownCancel(wrapped) {
			return err
		}
		return filterShutdownError(ctx, wrapped)
	}
	if isShutdownCancel(err) {
		return nil
	}
	return err
}

func (b *Bus) findMatchingHandlers(event string) []Handler {
	var result []Handler
	for prefix, list := range b.subscribers {
		if prefix == "" || prefix == "*" || strings.HasPrefix(event, prefix) {
			for _, sub := range list {
				result = append(result, sub.handler)
			}
		}
	}
	return result
}
