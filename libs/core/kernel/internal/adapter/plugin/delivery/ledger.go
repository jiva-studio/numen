package delivery

import "sync"

// ledger remembers, for each plugin, whether it was given its configuration, whether it refused it, and
// which plugin has not been configured since it started.
type ledger struct {
	mu                     sync.RWMutex
	delivered              map[string]bool
	rejected               map[string]bool
	awaitingFirstConfigure map[string]*firstConfigureWait
}

// firstConfigureWait is the wait of a plugin for its first configuration: done closes once every start that
// began it has ended it. A start that is stopped can still be ending while the next one begins.
type firstConfigureWait struct {
	done   chan struct{}
	starts int
}

func newLedger() *ledger {
	return &ledger{
		delivered:              make(map[string]bool),
		rejected:               make(map[string]bool),
		awaitingFirstConfigure: make(map[string]*firstConfigureWait),
	}
}

func (l *ledger) markAwaitingFirstConfigure(pluginID string) {
	l.mu.Lock()
	delete(l.delivered, pluginID)
	delete(l.rejected, pluginID)
	wait, ok := l.awaitingFirstConfigure[pluginID]
	if !ok {
		wait = &firstConfigureWait{done: make(chan struct{})}
		l.awaitingFirstConfigure[pluginID] = wait
	}
	wait.starts++
	l.mu.Unlock()
}

func (l *ledger) clearAwaitingFirstConfigure(pluginID string) {
	l.mu.Lock()
	if wait, ok := l.awaitingFirstConfigure[pluginID]; ok {
		wait.starts--
		if wait.starts == 0 {
			close(wait.done)
			delete(l.awaitingFirstConfigure, pluginID)
		}
	}
	l.mu.Unlock()
}

func (l *ledger) isAwaitingFirstConfigure(pluginID string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	_, ok := l.awaitingFirstConfigure[pluginID]
	return ok
}

func (l *ledger) getFirstConfigureChan(pluginID string) <-chan struct{} {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if wait, ok := l.awaitingFirstConfigure[pluginID]; ok {
		return wait.done
	}
	return nil
}

func (l *ledger) forget(pluginIDs []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, id := range pluginIDs {
		delete(l.delivered, id)
		delete(l.rejected, id)
	}
}

func (l *ledger) isDue(pluginID string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	_, isAwaiting := l.awaitingFirstConfigure[pluginID]
	return !isAwaiting && !l.delivered[pluginID] && !l.rejected[pluginID]
}

func (l *ledger) recordOutcome(pluginID string, sendErr error, isCallerFailure bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.delivered, pluginID)
	switch {
	case sendErr == nil:
		l.delivered[pluginID] = true
		delete(l.rejected, pluginID)
	case !isCallerFailure:
		l.rejected[pluginID] = true
	}
}
