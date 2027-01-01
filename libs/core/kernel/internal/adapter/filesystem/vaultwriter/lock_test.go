package vaultwriter

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// The lock map is never pruned, so what bounds it is what can be a key. A key
// is the folder as the filesystem resolves it, so every spelling of one vault
// root is the one entry — and two writers on one folder spelled two ways are
func TestEverySpellingOfAVaultRootIsTheOneLock(t *testing.T) {
	root := t.TempDir()
	linked := filepath.Join(t.TempDir(), "vault")
	if err := os.Symlink(root, linked); err != nil {
		t.Skipf("this machine does not make symlinks: %v", err)
	}

	locks := NewLocks()
	want := locks.getLock(root)
	for _, spelling := range []string{
		root,
		root + string(filepath.Separator),
		filepath.Join(root, "."),
		filepath.Join(root, "notes", ".."),
		linked,
	} {
		if got := locks.getLock(spelling); got != want {
			t.Errorf("%q is locked under a second lock of its own", spelling)
		}
	}
}

func TestLocksReturnErrorsWithoutAcquiringTheVault(t *testing.T) {
	t.Parallel()
	v := domain.Vault{Path: t.TempDir()}
	empty := VaultWriters{}
	for _, acquire := range []func(context.Context, domain.Vault) (func(), error){empty.Lock, empty.LockMove, empty.ExcludeMoves} {
		release, err := acquire(t.Context(), v)
		if release != nil || !errors.Is(err, ErrNoLocks) {
			t.Errorf("acquiring without locks returned a release function or the wrong error: %v", err)
		}
	}
	writers := VaultWriters{Locks: NewLocks()}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, acquire := range []func(context.Context, domain.Vault) (func(), error){writers.Lock, writers.LockMove, writers.ExcludeMoves} {
		release, err := acquire(ctx, v)
		if release != nil || !errors.Is(err, context.Canceled) {
			t.Errorf("acquiring after cancellation returned a release function or the wrong error: %v", err)
		}
	}
}

func TestMoveLocksShareOneUnitAndExcludeAllMoves(t *testing.T) {
	t.Parallel()
	v := domain.Vault{Path: t.TempDir()}
	writers := VaultWriters{Locks: NewLocks()}
	moves := writers.Locks.getLock(v.Path).moves
	release, err := writers.LockMove(t.Context(), v)
	if err != nil {
		t.Fatal(err)
	}
	if !moves.TryAcquire(maxMoves - 1) {
		release()
		t.Fatal("a move reserved more than one unit")
	}
	moves.Release(maxMoves - 1)
	release()
	exclude, err := writers.ExcludeMoves(t.Context(), v)
	if err != nil {
		t.Fatal(err)
	}
	defer exclude()
	if moves.TryAcquire(1) {
		moves.Release(1)
		t.Error("a move was allowed during exclusion")
	}
}
