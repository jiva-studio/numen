package devicelink

import "sync"

// changeSignal tells the listeners that the link or the revoke in progress changed.
type changeSignal struct {
	mu        sync.Mutex
	listeners []func()
}

func (s *changeSignal) subscribe(listener func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listeners = append(s.listeners, listener)
}

func (s *changeSignal) notify() {
	// Called under the lock of the store: a listener returns at once and takes none.
	s.mu.Lock()
	listeners := append([]func(){}, s.listeners...)
	s.mu.Unlock()
	for _, listener := range listeners {
		listener()
	}
}

type changeNotifier interface{ notify() }

type changeSource interface {
	changeNotifier
	subscribe(listener func())
}
