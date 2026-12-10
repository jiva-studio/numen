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
	holds := hold.NewLocks(locks, testsupport.NewClock(), testsupport.NewEntropy(), hold.LockHold)

	id, err := holds.Execute(t.Context(), "md.numen.a", domain.Vault{})
	if err != nil {
		t.Fatal(err)
	}
	if locks.getCount() != 1 {
		t.Fatalf("count %d locks after the hold began, want 1", locks.getCount())
	}
	holds.Release("md.numen.a", id)
	holds.Release("md.numen.a", id)
	if locks.getCount() != 0 {
		t.Errorf("count %d locks after the release, want 0", locks.getCount())
	}
}

func TestAHoldIsNotReleasedByAnotherOwner(t *testing.T) {
	locks := &fakeLocks{}
	holds := hold.NewLocks(locks, testsupport.NewClock(), testsupport.NewEntropy(), hold.LockHold)

	id, err := holds.Execute(t.Context(), "md.numen.a", domain.Vault{})
	if err != nil {
		t.Fatal(err)
	}
	holds.Release("md.numen.b", id)
	if locks.getCount() != 1 {
		t.Fatalf("count %d locks after release by another owner, want 1", locks.getCount())
	}
	holds.Release("md.numen.a", id)
	if locks.getCount() != 0 {
		t.Errorf("count %d locks after release by owner, want 0", locks.getCount())
	}
}

func TestReleaseOwnerReleasesOnlyThatOwnersHolds(t *testing.T) {
	locks := &fakeLocks{}
	clock := testsupport.NewClock()
	holds := hold.NewLocks(locks, clock, testsupport.NewEntropy(), time.Minute)

	if _, err := holds.Execute(t.Context(), "md.numen.a", domain.Vault{ID: "v1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := holds.Execute(t.Context(), "md.numen.a", domain.Vault{ID: "v2"}); err != nil {
		t.Fatal(err)
	}
	otherID, err := holds.Execute(t.Context(), "md.numen.b", domain.Vault{ID: "v3"})
	if err != nil {
		t.Fatal(err)
	}
	if locks.getCount() != 3 {
		t.Fatalf("count %d locks before release, want 3", locks.getCount())
	}

	holds.ReleaseOwner("md.numen.a")
	holds.ReleaseOwner("md.numen.a")
	if locks.getCount() != 1 {
		t.Fatalf("count %d locks after releasing owner a, want 1", locks.getCount())
	}

	clock.Advance(30 * time.Second)
	if locks.getCount() != 1 {
		t.Fatalf("count %d locks before owner b hold expires, want 1", locks.getCount())
	}
	holds.Release("md.numen.b", otherID)
	if locks.getCount() != 0 {
		t.Errorf("count %d locks after releasing owner b, want 0", locks.getCount())
	}
}

func TestAHoldThatEndedIsReleasedWithoutTheHolder(t *testing.T) {
	locks := &fakeLocks{}
	clock := testsupport.NewClock()
	holds := hold.NewLocks(locks, clock, testsupport.NewEntropy(), time.Minute)

	if _, err := holds.Execute(t.Context(), "md.numen.a", domain.Vault{}); err != nil {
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
	holds := hold.NewLocks(locks, clock, testsupport.NewEntropy(), time.Minute)

	id, err := holds.Execute(t.Context(), "md.numen.a", domain.Vault{})
	if err != nil {
		t.Fatal(err)
	}
	holds.Release("md.numen.a", id)
	next, err := holds.Execute(t.Context(), "md.numen.a", domain.Vault{})
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)

	if locks.getCount() != 0 {
		t.Errorf("count %d locks after both holds ended, want 0", locks.getCount())
	}
	holds.Release("md.numen.a", next)
	if locks.getCount() != 0 {
		t.Errorf("count %d locks after a release of a hold that ended, want 0", locks.getCount())
	}
}

func TestAHoldKeepsTheLockOfALaterHoldWhenItsOwnTimerWasStopped(t *testing.T) {
	locks := &fakeLocks{}
	clock := testsupport.NewClock()
	holds := hold.NewLocks(locks, clock, testsupport.NewEntropy(), time.Minute)

	id, err := holds.Execute(t.Context(), "md.numen.a", domain.Vault{})
	if err != nil {
		t.Fatal(err)
	}
	holds.Release("md.numen.a", id)
	clock.Advance(30 * time.Second)
	if _, err := holds.Execute(t.Context(), "md.numen.a", domain.Vault{}); err != nil {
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
	holds := hold.NewLocks(locks, testsupport.NewClock(), testsupport.NewEntropy(), hold.LockHold)

	id, err := holds.Execute(ctx, "md.numen.a", domain.Vault{})

	if err == nil {
		t.Errorf("a canceled caller got the hold %q", id)
	}
	if locks.getCount() != 0 {
		t.Errorf("count %d locks after the cancel, want 0", locks.getCount())
	}
}

type clearingLocks struct {
	fakeLocks
	onLock func()
}

func (l *clearingLocks) Lock(ctx context.Context, v domain.Vault) (func(), error) {
	release, err := l.fakeLocks.Lock(ctx, v)
	l.onLock()
	return release, err
}

func TestAHoldForAnOwnerClearedDuringAcquisitionIsReleased(t *testing.T) {
	locks := &clearingLocks{}
	holds := hold.NewLocks(locks, testsupport.NewClock(), testsupport.NewEntropy(), hold.LockHold)
	locks.onLock = func() { holds.ReleaseOwner("md.numen.a") }

	id, err := holds.Execute(t.Context(), "md.numen.a", domain.Vault{})

	if err == nil {
		t.Errorf("a cleared owner got the hold %q", id)
	}
	if locks.getCount() != 0 {
		t.Errorf("count %d locks after owner clear during acquisition, want 0", locks.getCount())
	}
}
