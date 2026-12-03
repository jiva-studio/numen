package identity

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// RequirementSink receives whether a condition of the host that a plugin manifest requires holds.
type RequirementSink interface {
	SetMet(requirement string, met bool)
}

// PluginRefresher matches the plugins that require a condition of the host to it.
type PluginRefresher interface {
	Refresh(ctx context.Context)
}

// Presence reports whether this device has an identity and tells when that may have changed.
type Presence interface {
	IsPresent(ctx context.Context) bool
	OnChange(listener func())
}

// PublishPresence tells the plugin runtime whether this device has an identity, now and at each change of it, so
// that a backend which requires the identity starts and stops with it.
type PublishPresence struct {
	account   Presence
	sink      RequirementSink
	refresher PluginRefresher

	queue *presenceQueue
}

// presenceQueue holds whether a publication is wanted and whether one is running.
type presenceQueue struct {
	publishing sync.Mutex

	mu      sync.Mutex
	running bool
	dirty   bool
}

// NewPublishPresence returns the use case over the account.
func NewPublishPresence(account Presence, sink RequirementSink, refresher PluginRefresher) *PublishPresence {
	return &PublishPresence{account: account, sink: sink, refresher: refresher, queue: &presenceQueue{}}
}

// Follow publishes the presence now, and again with a refresh of the plugins after each change of the account. A
// change only schedules the publication, because the account tells it under the lock of a store that IsPresent takes;
// each publication reads the presence and hands it to the sink under one lock, so the publications, the first
// one included, run one at a time and the last read is the value the sink keeps.
func (u *PublishPresence) Follow(ctx context.Context) {
	scheduled := context.WithoutCancel(ctx)
	u.account.OnChange(func() { u.schedule(scheduled) })
	u.publish(ctx)
}

func (u *PublishPresence) schedule(ctx context.Context) {
	u.queue.mu.Lock()
	u.queue.dirty = true
	if u.queue.running {
		u.queue.mu.Unlock()
		return
	}
	u.queue.running = true
	u.queue.mu.Unlock()
	go u.drain(ctx)
}

func (u *PublishPresence) drain(ctx context.Context) {
	for {
		u.queue.mu.Lock()
		if !u.queue.dirty {
			u.queue.running = false
			u.queue.mu.Unlock()
			return
		}
		u.queue.dirty = false
		u.queue.mu.Unlock()
		u.publish(ctx)
		u.refresher.Refresh(ctx)
	}
}

func (u *PublishPresence) publish(ctx context.Context) {
	u.queue.publishing.Lock()
	defer u.queue.publishing.Unlock()
	u.sink.SetMet(manifest.RequirementIdentity, u.account.IsPresent(ctx))
}
