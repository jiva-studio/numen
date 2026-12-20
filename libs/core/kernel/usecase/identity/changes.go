package identity

import (
	"context"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
)

// changeSignal tells the listeners that something the identity of this device is made of changed: the record or the
// restore that waits for a chain.
type changeSignal struct {
	mu        sync.Mutex
	listeners []*changeListener
}

type changeListener struct{ call func() }

func (s *changeSignal) subscribe(listener func()) { s.watch(listener) }

// watch adds listener and returns the function that removes it.
func (s *changeSignal) watch(listener func()) func() {
	added := &changeListener{call: listener}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listeners = append(s.listeners, added)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.listeners = slices.DeleteFunc(s.listeners, func(one *changeListener) bool { return one == added })
	}
}

func (s *changeSignal) notify() {
	// Called under the lock of a store: a listener returns at once and takes none.
	s.mu.Lock()
	listeners := slices.Clone(s.listeners)
	s.mu.Unlock()
	for _, listener := range listeners {
		listener.call()
	}
}

// watchedKeys notifies the signal when the record of the identity is written or deleted.
type watchedKeys struct {
	pluginport.KeyStore
	signal changeNotifier
}

func (k watchedKeys) SetKey(ctx context.Context, name, key string) error {
	err := k.KeyStore.SetKey(ctx, name, key)
	if err == nil && name == keyName {
		k.signal.notify()
	}
	return err
}

func (k watchedKeys) DeleteKey(ctx context.Context, name string) error {
	err := k.KeyStore.DeleteKey(ctx, name)
	if err == nil && name == keyName {
		k.signal.notify()
	}
	return err
}

type changeNotifier interface{ notify() }

type changeSource interface {
	changeNotifier
	subscribe(listener func())
	watch(listener func()) func()
}
