package hoststore_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const lockedVault = domain.VaultID("locked")

func TestLockPass_ReturnsErrPassCanceledToAPassThatGetsTheVaultWhileACancelAndLockWaitsForIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		links := hoststore.NewLinks(hoststore.New(nil))
		release, err := links.LockVault(t.Context(), lockedVault)
		if err != nil {
			t.Fatal(err)
		}
		passed := make(chan error, 1)
		go func() {
			_, unlock, err := links.LockPass(t.Context(), lockedVault)
			if err == nil {
				unlock()
			}
			passed <- err
		}()
		synctest.Wait()
		preempted := make(chan func(), 1)
		go func() {
			unlock, err := links.CancelAndLock(t.Context(), lockedVault)
			if err != nil {
				t.Error(err)
				unlock = func() {}
			}
			preempted <- unlock
		}()
		synctest.Wait()

		release()

		if err := <-passed; !errors.Is(err, ports.ErrPassCanceled) {
			t.Errorf("LockPass() = %v, want ErrPassCanceled while a CancelAndLock waits for the vault", err)
		}
		(<-preempted)()
	})
}

func TestLockPass_GetsTheVaultAfterACancelAndLockReleasedIt(t *testing.T) {
	t.Parallel()
	links := hoststore.NewLinks(hoststore.New(nil))
	unlock, err := links.CancelAndLock(t.Context(), lockedVault)
	if err != nil {
		t.Fatal(err)
	}
	unlock()

	_, unlockPass, err := links.LockPass(t.Context(), lockedVault)
	if err != nil {
		t.Fatalf("LockPass() = %v, want the vault once no CancelAndLock waits for it", err)
	}
	unlockPass()
}

func TestLockPass_ReturnsTheErrorOfItsContextWhileTheVaultIsHeld(t *testing.T) {
	t.Parallel()
	links := hoststore.NewLinks(hoststore.New(nil))
	release, err := links.LockVault(t.Context(), lockedVault)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, _, err := links.LockPass(ctx, lockedVault); !errors.Is(err, context.Canceled) {
		t.Errorf("LockPass() = %v, want the error of its context", err)
	}
}

func TestLockPass_EndsTheContextOfThePassAtItsRelease(t *testing.T) {
	t.Parallel()
	links := hoststore.NewLinks(hoststore.New(nil))
	passCtx, unlock, err := links.LockPass(t.Context(), lockedVault)
	if err != nil {
		t.Fatal(err)
	}

	unlock()

	if passCtx.Err() == nil {
		t.Error("the context of the pass is live after its release")
	}
}

func TestLockVault_CountsTheMovedBytesOfOnePassFromTheLockToTheRelease(t *testing.T) {
	t.Parallel()
	links := hoststore.NewLinks(hoststore.New(nil))
	links.AddPendingBytes(lockedVault, 10)
	links.AddMovedBytes(lockedVault, 4)

	release, err := links.LockVault(t.Context(), lockedVault)
	if err != nil {
		t.Fatal(err)
	}
	if moved, pending := links.GetMovedBytes(lockedVault); moved != 0 || pending != 0 {
		t.Errorf("moved bytes at the lock = %d of %d, want none of an earlier pass", moved, pending)
	}
	links.AddPendingBytes(lockedVault, 8)
	links.AddMovedBytes(lockedVault, 3)
	release()

	if moved, pending := links.GetMovedBytes(lockedVault); moved != 0 || pending != 0 {
		t.Errorf("moved bytes after the release = %d of %d, want none", moved, pending)
	}
}
