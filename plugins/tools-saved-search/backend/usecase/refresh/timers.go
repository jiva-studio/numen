package refresh

import (
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
)

// timers hold, for each vault, the timer that runs its due searches when the earliest wait of a stale
// search ends, while the process lives. No lease is held for it.
type timers struct {
	mu     sync.Mutex
	timer  ports.Timer
	timers map[domain.VaultID]func() bool
}

func newTimers(timer ports.Timer) *timers {
	return &timers{mu: sync.Mutex{}, timer: timer, timers: map[domain.VaultID]func() bool{}}
}

func (t *timers) set(vault domain.VaultID, delay time.Duration, run func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if stop, isSet := t.timers[vault]; isSet {
		stop()
		delete(t.timers, vault)
	}
	if delay > 0 {
		t.timers[vault] = t.timer.Schedule(delay, run)
	}
}
