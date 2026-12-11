package identity_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	presence := identity.NewPublishPresence(sink, refresh, k.account)
	t.Cleanup(presence.Close)
	presence.Follow(t.Context())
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
		return sink.isMet(manifest.RequirementIdentity) && sink.isMet(plugindomain.ConditionIdentityWork) && refresh.count.Load() > 0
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

	presence := identity.NewPublishPresence(sink, refresh, &changingPresence{})
	t.Cleanup(presence.Close)
	presence.Follow(t.Context())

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

func (p *switchedPresence) HasPendingWork(context.Context) bool {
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
	presence := identity.NewPublishPresence(sink, refresh, k.account, linking)
	t.Cleanup(presence.Close)
	presence.Follow(t.Context())

	linking.set(true)
	testsupport.WaitFor(t, func() bool {
		return sink.isMet(manifest.RequirementIdentity) && sink.isMet(plugindomain.ConditionIdentityWork) && refresh.count.Load() > 0
	})
	linking.set(false)

	testsupport.WaitFor(t, func() bool {
		return !sink.isMet(manifest.RequirementIdentity) && !sink.isMet(plugindomain.ConditionIdentityWork)
	})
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

type blockingRefresher struct {
	calls    atomic.Int32
	started  chan struct{}
	canceled chan struct{}
	release  chan struct{}
	exited   chan struct{}
}

func (r *blockingRefresher) Refresh(ctx context.Context) {
	r.calls.Add(1)
	defer close(r.exited)
	close(r.started)
	<-ctx.Done()
	close(r.canceled)
	<-r.release
}

func TestPublishPresence_CloseCancelsAndWaitsForBackgroundRefresh(t *testing.T) {
	t.Parallel()
	sink := &recordedRequirements{met: map[string]bool{}}
	source := &switchedPresence{}
	refresher := &blockingRefresher{
		started:  make(chan struct{}),
		canceled: make(chan struct{}),
		release:  make(chan struct{}),
		exited:   make(chan struct{}),
	}
	presence := identity.NewPublishPresence(sink, refresher, source)
	presence.Follow(t.Context())

	source.set(true)
	select {
	case <-refresher.started:
	case <-time.After(5 * time.Second):
		t.Fatal("background presence refresh did not start")
	}

	closeDone := make(chan struct{})
	go func() {
		presence.Close()
		close(closeDone)
	}()

	select {
	case <-refresher.canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("Close() did not cancel background presence refresh context")
	}

	select {
	case <-closeDone:
		t.Fatal("Close() returned before background presence refresh exited")
	default:
	}

	close(refresher.release)
	select {
	case <-closeDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Close() did not return after background presence refresh exited")
	}

	select {
	case <-refresher.exited:
	default:
		t.Fatal("background presence goroutine outlived Close()")
	}

	// Changes after Close must not schedule new refreshes.
	source.set(false)
	if calls := refresher.calls.Load(); calls != 1 {
		t.Fatalf("refresh calls after Close() = %d, want 1", calls)
	}
}
