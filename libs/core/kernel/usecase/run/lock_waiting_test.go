package run

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
)

func TestHasWaitingReportsARunWaitingForTheLock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lock := &Lock{}
		release, err := lock.Acquire(t.Context(), true, nil)
		if err != nil {
			t.Fatal(err)
		}
		if lock.HasWaiting() {
			t.Fatal("a lock taken by one run reports a waiting run")
		}

		granted := make(chan func(), 1)
		go func() {
			next, err := lock.Acquire(t.Context(), false, nil)
			if err == nil {
				granted <- next
			}
		}()
		synctest.Wait()
		if !lock.HasWaiting() {
			t.Fatal("a run waits, and the lock reports none")
		}

		release()
		synctest.Wait()
		(<-granted)()
		if lock.HasWaiting() {
			t.Fatal("the waiting run was served, and the lock still reports one")
		}
	})
}

func TestEnqueueWorkReturnsTheEndOfTheCallerWhileItWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lock := &Lock{}
		work := NewPluginWork(lock, NewTasks(), nil)
		release, err := lock.Acquire(t.Context(), true, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		ctx, cancel := context.WithCancel(t.Context())
		errs := make(chan error, 1)
		go func() {
			lease, err := work.EnqueueWork(ctx, "transcriber", false, nil)
			if lease != nil {
				lease.Release()
			}
			errs <- err
		}()
		synctest.Wait()

		cancel()
		synctest.Wait()

		if err := <-errs; !errors.Is(err, context.Canceled) {
			t.Fatalf("EnqueueWork() = %v, want %v", err, context.Canceled)
		}
	})
}
