package identity_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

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

func TestPublishPresence_PublishesThePresenceAtOnceWithoutRefreshing(t *testing.T) {
	t.Parallel()
	k := newPresenceKit()
	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	sink, refresh := &recordedRequirements{met: map[string]bool{}}, &countedRefresh{}

	identity.NewPublishPresence(k.account, sink, refresh).Follow(t.Context())

	if !sink.isMet(manifest.RequirementIdentity) || refresh.count.Load() != 0 {
		t.Errorf("identity met = %v, refreshes = %d, want met and none", sink.isMet(manifest.RequirementIdentity), refresh.count.Load())
	}
}

func TestPublishPresence_FollowsTheCreationAndTheDeletionAndRefreshesOnEach(t *testing.T) {
	t.Parallel()
	k := newPresenceKit()
	sink, refresh := &recordedRequirements{met: map[string]bool{}}, &countedRefresh{}
	identity.NewPublishPresence(k.account, sink, refresh).Follow(t.Context())

	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	created, afterCreate := sink.isMet(manifest.RequirementIdentity), refresh.count.Load()
	if err := k.delete.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !created || afterCreate == 0 {
		t.Errorf("after the creation met = %v and %d refreshes, want met and some", created, afterCreate)
	}
	if sink.isMet(manifest.RequirementIdentity) || refresh.count.Load() <= afterCreate {
		t.Errorf("after the deletion met = %v and %d refreshes, want unmet and more than %d", sink.isMet(manifest.RequirementIdentity), refresh.count.Load(), afterCreate)
	}
}
