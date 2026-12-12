package container

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type presenceSink struct {
	mu  sync.Mutex
	met bool
}

func (s *presenceSink) SetMet(requirement string, met bool) {
	if requirement != manifest.RequirementIdentity {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.met = met
}

func (s *presenceSink) isMet() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.met
}

type countedRefreshes struct {
	mu    sync.Mutex
	count int
}

func (c *countedRefreshes) Refresh(context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.count++
}

func (c *countedRefreshes) getCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.count
}

func TestSetKeys_PublishesThePresenceOfTheReplacementStore(t *testing.T) {
	t.Parallel()
	res := &Resources{
		Stores: identity.Stores{Keys: memoryKeys{}, Chains: &memoryChain{}, Progress: identity.NewProgress()},
		now:    testsupport.NewClockAt(time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)),
	}
	sink, refresh := &presenceSink{}, &countedRefreshes{}
	identity.NewPublishPresence(sink, refresh, openAccount(res)).Follow(t.Context())

	SetKeys(res, memoryKeys{"identity": "record"})
	GetIdentityProgress(res).NotifyChange()

	testsupport.WaitFor(t, func() bool { return sink.isMet() && refresh.getCount() > 0 })
	SetKeys(res, memoryKeys{})
	GetIdentityProgress(res).NotifyChange()
	testsupport.WaitFor(t, func() bool { return !sink.isMet() })
}
