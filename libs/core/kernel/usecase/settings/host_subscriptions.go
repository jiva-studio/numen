package settings

import (
	"context"
	"sync"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// HostKey identifies one plugin host to HostSubscriptions. The container makes one per host and hands the
// same pointer to everything that subscribes or unsubscribes it.
type HostKey struct{ _ byte }

// HostSubscriptions keeps the delivery of setting changes to the plugin hosts, one per host key.
type HostSubscriptions struct {
	hosts sync.Map
}

// hostSubscription is the delivery of setting changes to one plugin host.
type hostSubscription struct {
	mu          sync.Mutex
	unsubscribe func()
	ended       chan struct{}
}

// Subscribe delivers each batch of setting changes to deliver with ctx, once per host. A host that is
// already subscribed is left as it is. A nil host key is never remembered, so each call subscribes anew.
func (s *HostSubscriptions) Subscribe(
	ctx context.Context, host *HostKey, subscribe ChangeSubscriber, deliver func(context.Context, []settingsdomain.Setting),
) {
	var one *hostSubscription
	if host != nil {
		one = &hostSubscription{}
		one.mu.Lock()
		defer one.mu.Unlock()
		if _, isSubscribed := s.hosts.LoadOrStore(host, one); isSubscribed {
			return
		}
	}
	changes, unsubscribe := subscribe()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		for batch := range changes {
			deliver(ctx, batch)
		}
	}()
	if one != nil {
		one.unsubscribe, one.ended = unsubscribe, ended
	}
}

// Unsubscribe ends the delivery to the host and returns after the batch being delivered has been
// handled.
func (s *HostSubscriptions) Unsubscribe(host *HostKey) {
	if host == nil {
		return
	}
	found, isSubscribed := s.hosts.LoadAndDelete(host)
	if !isSubscribed {
		return
	}
	one, isHostSubscription := found.(*hostSubscription)
	if !isHostSubscription {
		return
	}
	one.mu.Lock()
	defer one.mu.Unlock()
	one.unsubscribe()
	<-one.ended
}
