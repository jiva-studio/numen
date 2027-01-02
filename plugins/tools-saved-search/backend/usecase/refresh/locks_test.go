package refresh

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
)

func TestTheVaultRunsOnlyOneBatchAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		locks := newVaultLocks()
		release, err := locks.lockBatch(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if unlock, err := locks.lockBatch(ctx, unitVault); !errors.Is(err, context.Canceled) {
			unlock()
			t.Errorf("the second batch entered the vault, err = %v", err)
		}
	})
}

func TestTheVaultFollowsOnlyOneFeedAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		locks := newVaultLocks()
		release, err := locks.lockFeed(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			unlock, err := locks.lockFeed(ctx, unitVault)
			if unlock != nil {
				unlock()
			}
			done <- err
		}()
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("second feed returned %v before the first completed", err)
		default:
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("second feed lock returned %v, want cancellation", err)
		}
	})
}

func TestCanceledWaitersDoNotBlockLaterRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		locks := newVaultLocks()
		release, err := locks.lockInteractive(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		for _, isBackground := range []bool{false, true} {
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			go func() {
				if isBackground {
					_, _, err := locks.lockBackground(ctx, unitVault)
					done <- err
					return
				}
				_, err := locks.lockInteractive(ctx, unitVault)
				done <- err
			}()
			synctest.Wait()
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled waiter returned %v", err)
			}
			lock := locks.getVaultLock(unitVault)
			if !lock.isHeld || len(lock.interactive) != 0 || len(lock.background) != 0 {
				t.Fatal("canceling a waiter changed the active run or kept a place in the queue")
			}
		}
		release()
		run, unlock, err := locks.lockBackground(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		unlock()
		if !errors.Is(run.Err(), context.Canceled) {
			t.Errorf("background context after release = %v", run.Err())
		}
	})
}

func TestAQueuedBackgroundRunYieldsToAnInteractiveRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		locks := newVaultLocks()
		release, err := locks.lockInteractive(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			run, unlock, err := locks.lockBackground(t.Context(), unitVault)
			if err != nil {
				done <- err
				return
			}
			defer unlock()
			<-run.Done()
			done <- context.Cause(run)
		}()
		synctest.Wait()
		release()
		synctest.Wait()
		unlock, err := locks.lockInteractive(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		if err := <-done; !errors.Is(err, errYielded) {
			t.Errorf("background run ended with %v, want the interactive run to take its place", err)
		}
	})
}

func TestCancellationAfterAWaiterWasChosenReleasesTheVault(t *testing.T) {
	locks := newVaultLocks()
	lock := locks.getVaultLock(unitVault)
	lock.isHeld = true
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	// The waiter has already left the queue when cancellation wins the select.
	if _, err := locks.wait(ctx, lock, &lockWaiter{ready: make(chan struct{})}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if lock.isHeld {
		t.Error("the canceled waiter still holds the vault")
	}
}

func TestCancellationKeepsTheFirstWaiterInEitherQueue(t *testing.T) {
	locks := newVaultLocks()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, isBackground := range []bool{false, true} {
		waiter := &lockWaiter{ready: make(chan struct{})}
		first := &lockWaiter{ready: make(chan struct{})}
		lock := &vaultLock{isHeld: true}
		queue := &lock.interactive
		if isBackground {
			queue = &lock.background
		}
		*queue = []*lockWaiter{first, waiter}
		if _, err := locks.wait(ctx, lock, waiter); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if len(*queue) != 1 || (*queue)[0] != first {
			t.Fatal("canceling the second waiter changed the first waiter's place")
		}
		select {
		case <-first.ready:
			t.Fatal("the canceled waiter gave away the active run's lock")
		default:
		}
	}
}

func TestRemovingTheOnlyWaiterEmptiesTheQueue(t *testing.T) {
	waiter := &lockWaiter{ready: make(chan struct{})}
	queue := []*lockWaiter{waiter}
	if !removeWaiter(&queue, waiter) || len(queue) != 0 {
		t.Fatal("the only waiter was left in the queue")
	}
}
