package hold_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/hold"
)

type fakeLocks struct {
	mu      sync.Mutex
	count   int
	maximum int
}

func (l *fakeLocks) Lock(_ context.Context, _ domain.Vault) (func(), error) {
	l.mu.Lock()
	l.count++
	l.maximum = max(l.maximum, l.count)
	l.mu.Unlock()
	return func() {
		l.mu.Lock()
		l.count--
		l.mu.Unlock()
	}, nil
}

func (l *fakeLocks) getCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.count
}

func TestAHoldIsReleasedByItsID(t *testing.T) {
	locks := &fakeLocks{}
	hold := hold.NewLocks(locks, testsupport.NewClock(), hold.LockHold)

	id, err := hold.Execute(t.Context(), domain.Vault{})
	if err != nil {
		t.Fatal(err)
	}
	if locks.getCount() != 1 {
		t.Fatalf("count %d locks after the hold began, want 1", locks.getCount())
	}
	hold.Release(id)
	hold.Release(id)
	if locks.getCount() != 0 {
		t.Errorf("count %d locks after the release, want 0", locks.getCount())
	}
}

func TestAHoldThatEndedIsReleasedWithoutTheHolder(t *testing.T) {
	locks := &fakeLocks{}
	clock := testsupport.NewClock()
	hold := hold.NewLocks(locks, clock, time.Minute)

	if _, err := hold.Execute(t.Context(), domain.Vault{}); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute - time.Nanosecond)
	if locks.getCount() != 1 {
		t.Fatalf("count %d locks before the hold ended, want 1", locks.getCount())
	}
	clock.Advance(time.Nanosecond)
	if locks.getCount() != 0 {
		t.Errorf("count %d locks after the hold ended, want 0", locks.getCount())
	}
}

func TestAHoldReleasedBeforeItsEndIsReleasedOnce(t *testing.T) {
	locks := &fakeLocks{}
	clock := testsupport.NewClock()
	hold := hold.NewLocks(locks, clock, time.Minute)

	id, err := hold.Execute(t.Context(), domain.Vault{})
	if err != nil {
		t.Fatal(err)
	}
	hold.Release(id)
	next, err := hold.Execute(t.Context(), domain.Vault{})
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)

	if locks.getCount() != 0 {
		t.Errorf("count %d locks after both holds ended, want 0", locks.getCount())
	}
	hold.Release(next)
	if locks.getCount() != 0 {
		t.Errorf("count %d locks after a release of a hold that ended, want 0", locks.getCount())
	}
}

func TestAHoldKeepsTheLockOfALaterHoldWhenItsOwnTimerWasStopped(t *testing.T) {
	locks := &fakeLocks{}
	clock := testsupport.NewClock()
	hold := hold.NewLocks(locks, clock, time.Minute)

	id, err := hold.Execute(t.Context(), domain.Vault{})
	if err != nil {
		t.Fatal(err)
	}
	hold.Release(id)
	clock.Advance(30 * time.Second)
	if _, err := hold.Execute(t.Context(), domain.Vault{}); err != nil {
		t.Fatal(err)
	}
	clock.Advance(30 * time.Second)

	if locks.getCount() != 1 {
		t.Errorf("count %d locks, want the later hold kept", locks.getCount())
	}
}

type cancelingLocks struct {
	fakeLocks
	cancel context.CancelFunc
}

func (l *cancelingLocks) Lock(ctx context.Context, v domain.Vault) (func(), error) {
	release, err := l.fakeLocks.Lock(ctx, v)
	l.cancel()
	return release, err
}

func TestAHoldForACallerCanceledDuringTheLockIsReleased(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	locks := &cancelingLocks{cancel: cancel}
	hold := hold.NewLocks(locks, testsupport.NewClock(), hold.LockHold)

	id, err := hold.Execute(ctx, domain.Vault{})

	if err == nil {
		t.Errorf("a canceled caller got the hold %q", id)
	}
	if locks.getCount() != 0 {
		t.Errorf("count %d locks after the cancel, want 0", locks.getCount())
	}
}
