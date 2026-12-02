package settingevents

import (
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// Events delivers the settings that change to the readers that joined. Nil events have no reader, and they deliver nothing. It keeps the values the readers were
// last told, and it holds the stop function of the watch of the file while a reader is joined.
type Events struct {
	mu          sync.Mutex
	subscribers map[*subscriber]struct{}
	values      settings.Values
	stop        func()
}

// New returns events with no reader.
func New() *Events {
	return &Events{subscribers: map[*subscriber]struct{}{}}
}

// Join adds a reader. isFirst is true when no reader was joined before, and then the caller starts the watch
// of the file and passes the values and the stop function of the watch to Start. The returned function stops
// the delivery and closes the channel; the last reader to leave stops the watch.
func (e *Events) Join() (changes <-chan []settings.Setting, leave func(), isFirst bool) {
	if e == nil {
		closed := make(chan []settings.Setting)
		close(closed)
		return closed, func() {}, false
	}
	one := newSubscriber()
	e.mu.Lock()
	isFirst = len(e.subscribers) == 0
	e.subscribers[one] = struct{}{}
	e.mu.Unlock()
	go one.deliver()

	return one.out, func() {
		one.once.Do(func() {
			close(one.leave)
			e.mu.Lock()
			defer e.mu.Unlock()
			delete(e.subscribers, one)
			if len(e.subscribers) == 0 {
				e.end()
			}
		})
	}, isFirst
}

// Start sets the values that a change is measured against, and the function that stops the watch of the
// file after the last reader is removed.
func (e *Events) Start(values settings.Values, stop func()) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.subscribers) == 0 {
		stop()
		return
	}
	e.values, e.stop = values, stop
}

// IsActive reports whether a reader waits for changes.
func (e *Events) IsActive() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.values != nil
}

func (e *Events) end() {
	if e.stop != nil {
		e.stop()
	}
	e.stop, e.values = nil, nil
}

// Publish delivers every setting of now that differs from what the readers were last told, as one batch.
func (e *Events) Publish(now settings.Values) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.values == nil {
		return
	}
	var batch []settings.Setting
	for _, key := range slices.Sorted(maps.Keys(merge(e.values, now))) {
		after, isSet := now[key]
		if !isSet {
			after = removed
		}
		if before, wasSet := e.values[key]; before != after || wasSet != isSet {
			batch = append(batch, settings.Setting{Path: settings.SplitPath(key), JSON: after})
		}
	}
	e.values = now
	for one := range e.subscribers {
		if len(batch) > 0 {
			one.push(slices.Clone(batch))
		}
	}
}

// removed is the value of a setting that no longer holds one: the null that resets a setting.
const removed = "null"

func merge(first, second settings.Values) map[string]struct{} {
	keys := make(map[string]struct{}, len(first)+len(second))
	for key := range first {
		keys[key] = struct{}{}
	}
	for key := range second {
		keys[key] = struct{}{}
	}
	return keys
}
