package identity

import (
	"context"
	"slices"
	"sync"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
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

// Presence reports whether this device has an identity or is on the way to one, and tells when that may have changed.
type Presence interface {
	IsPresent(ctx context.Context) bool
	OnChange(listener func())
}

// PendingRestore reports whether a restore of the identity waits for a plugin to complete it.
type PendingRestore interface {
	IsRestoring(ctx context.Context) bool
}

// PublishPresence tells the plugin runtime whether this device has an identity, now and at each change of it, so
// that a backend which requires the identity starts and stops with it.
type PublishPresence struct {
	sources   []Presence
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

// NewPublishPresence returns the use case over the sources: this device counts as having an identity when one of them
// reports it.
func NewPublishPresence(sink RequirementSink, refresher PluginRefresher, sources ...Presence) *PublishPresence {
	return &PublishPresence{sources: sources, sink: sink, refresher: refresher, queue: &presenceQueue{}}
}

// Follow publishes the presence now, and again with a refresh of the plugins after each change of a source. A
// change only schedules the publication, because a source tells it under the lock of a store that IsPresent takes;
// each publication reads the presence and hands it to the sink under one lock, so the publications, the first
// one included, run one at a time and the last read is the value the sink keeps.
func (u *PublishPresence) Follow(ctx context.Context) {
	scheduled := context.WithoutCancel(ctx)
	for _, source := range u.sources {
		source.OnChange(func() { u.schedule(scheduled) })
	}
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
	u.sink.SetMet(manifest.RequirementIdentity, slices.ContainsFunc(u.sources, func(source Presence) bool { return source.IsPresent(ctx) }))
	u.sink.SetMet(plugindomain.ConditionRestoring, slices.ContainsFunc(u.sources, func(source Presence) bool {
		restoring, isRestoring := source.(PendingRestore)
		return isRestoring && restoring.IsRestoring(ctx)
	}))
}
