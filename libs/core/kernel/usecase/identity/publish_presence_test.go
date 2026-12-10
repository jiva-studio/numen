package identity_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type recordedRequirements struct {
	mu  sync.Mutex
	met map[string]bool
}

func (r *recordedRequirements) SetMet(requirement string, met bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.met[requirement] = met
}

func (r *recordedRequirements) isMet(requirement string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.met[requirement]
}

type countedRefresh struct{ count atomic.Int32 }

func (c *countedRefresh) Refresh(context.Context) { c.count.Add(1) }

func follow(t *testing.T, k presenceKit) (*recordedRequirements, *countedRefresh) {
	t.Helper()
	sink, refresh := &recordedRequirements{met: map[string]bool{}}, &countedRefresh{}
	identity.NewPublishPresence(sink, refresh, k.account).Follow(t.Context())
	return sink, refresh
}

func TestPublishPresence_PublishesThePresenceAtOnceWithoutRefreshing(t *testing.T) {
	t.Parallel()
	k := newPresenceKit()
	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}

	sink, refresh := follow(t, k)

	if !sink.isMet(manifest.RequirementIdentity) || refresh.count.Load() != 0 {
		t.Errorf("identity met = %v, refreshes = %d, want met and none", sink.isMet(manifest.RequirementIdentity), refresh.count.Load())
	}
}

func TestPublishPresence_FollowsTheCreationAndTheDeletionAndRefreshesAfterEach(t *testing.T) {
	t.Parallel()
	k := newPresenceKit()
	sink, refresh := follow(t, k)

	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitFor(t, func() bool { return sink.isMet(manifest.RequirementIdentity) && refresh.count.Load() > 0 })
	afterCreate := refresh.count.Load()
	if err := k.delete.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	testsupport.WaitFor(t, func() bool { return !sink.isMet(manifest.RequirementIdentity) && refresh.count.Load() > afterCreate })
}

func TestPublishPresence_FollowsARestoreThatBeginsWithNoKeyRecord(t *testing.T) {
	t.Parallel()
	k := newPresenceKit()
	sink, refresh := follow(t, k)

	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}

	testsupport.WaitFor(t, func() bool {
		return sink.isMet(manifest.RequirementIdentity) && sink.isMet(plugindomain.ConditionRestoring) && refresh.count.Load() > 0
	})
}

// changingPresence changes its answer while it is read: the first read tells the listener of the change, and only then
// returns the stale answer, so the change reaches the queue before the first publication has handed its value to the
// sink.
type changingPresence struct {
	mu       sync.Mutex
	listener func()
	reads    int
}

func (p *changingPresence) IsPresent(context.Context) bool {
	p.mu.Lock()
	p.reads++
	first, listener := p.reads == 1, p.listener
	p.mu.Unlock()
	if first && listener != nil {
		listener()
	}
	return !first
}

func (p *changingPresence) OnChange(listener func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.listener = listener
}

func TestPublishPresence_PublishesTheLastReadWhenTheAccountChangesDuringTheFirstPublication(t *testing.T) {
	t.Parallel()
	sink, refresh := &recordedRequirements{met: map[string]bool{}}, &countedRefresh{}

	identity.NewPublishPresence(sink, refresh, &changingPresence{}).Follow(t.Context())

	testsupport.WaitFor(t, func() bool { return sink.isMet(manifest.RequirementIdentity) && refresh.count.Load() > 0 })
}

// switchedPresence is a source of presence the test turns on and off, as a link that starts and ends.
type switchedPresence struct {
	mu        sync.Mutex
	isOn      bool
	listeners []func()
}

func (p *switchedPresence) IsPresent(context.Context) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.isOn
}

func (p *switchedPresence) OnChange(listener func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.listeners = append(p.listeners, listener)
}

func (p *switchedPresence) set(isOn bool) {
	p.mu.Lock()
	p.isOn = isOn
	listeners := append([]func(){}, p.listeners...)
	p.mu.Unlock()
	for _, listener := range listeners {
		listener()
	}
}

func TestPublishPresence_IsMetWhileAnotherSourceIsPresentWithNoIdentity(t *testing.T) {
	t.Parallel()
	k := newPresenceKit()
	linking := &switchedPresence{}
	sink, refresh := &recordedRequirements{met: map[string]bool{}}, &countedRefresh{}
	identity.NewPublishPresence(sink, refresh, k.account, linking).Follow(t.Context())

	linking.set(true)
	testsupport.WaitFor(t, func() bool { return sink.isMet(manifest.RequirementIdentity) && refresh.count.Load() > 0 })
	linking.set(false)

	testsupport.WaitFor(t, func() bool { return !sink.isMet(manifest.RequirementIdentity) })
}

func TestProgress_NotifyChangeTellsTheListenersOfTheAccount(t *testing.T) {
	t.Parallel()
	k := newPresenceKit()
	before := k.changes.Load()

	k.progress.NotifyChange()

	if k.changes.Load() != before+1 {
		t.Errorf("changes told = %d, want %d", k.changes.Load(), before+1)
	}
}
