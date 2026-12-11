package hoststore_test

import (
	"context"
	"encoding/binary"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

const vaultName = "first"

type countingHost struct {
	ports.Host
	writes *atomic.Int64
}

func (h countingHost) Store(id domain.VaultID) ports.Store {
	return countingStore{Store: h.Host.Store(id), writes: h.writes}
}

type countingStore struct {
	ports.Store
	writes *atomic.Int64
}

func (s countingStore) Write(ctx context.Context, name string, content []byte) error {
	s.writes.Add(1)
	return s.Store.Write(ctx, name, content)
}

func newStateWithCounter(t *testing.T) (*hoststore.State, *atomic.Int64, domain.VaultID) {
	t.Helper()
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	writes := &atomic.Int64{}
	return hoststore.New(countingHost{Host: synctest.Host{Root: vault}, writes: writes}), writes, vault.Vault().ID
}

func fileID(n int) []byte { return binary.BigEndian.AppendUint32(nil, checkedint.ClampUint32(n)) }

func TestUpdateLink_TwoWritersLoseNoUpdate(t *testing.T) {
	state, _, id := newStateWithCounter(t)
	if err := hoststore.NewLinks(state).WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	const writers = 40
	var group sync.WaitGroup
	for n := range writers {
		group.Go(func() {
			err := hoststore.NewLinks(state).UpdateLink(t.Context(), id, func(link *vaultlink.Link) error {
				if n%2 == 0 {
					link.AddRemoved(vaultlink.RemovedFile{FileID: fileID(n), Version: checkedint.ClampUint64(n + 1)})
				} else {
					link.AddRetired(vaultlink.RetiredFile{FileID: fileID(n), Version: checkedint.ClampUint64(n + 1)})
				}
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()

	link, err := hoststore.NewLinks(state).ReadLink(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(link.Removed) != writers/2 || len(link.Retired) != writers/2 {
		t.Errorf("removed %d, retired %d, want %d each", len(link.Removed), len(link.Retired), writers/2)
	}
}

func TestUpdateLink_ANotConnectedVaultIsRefused(t *testing.T) {
	state, _, id := newStateWithCounter(t)

	err := hoststore.NewLinks(state).UpdateLink(t.Context(), id, func(*vaultlink.Link) error { return nil })

	if !errors.Is(err, vaultlink.ErrNotConnected) {
		t.Errorf("err = %v, want ErrNotConnected", err)
	}
}

func TestWriteLink_SkipsAnUnchangedLink(t *testing.T) {
	state, writes, id := newStateWithCounter(t)
	link := vaultlink.Link{RemoteVaultID: "00", ServerSeq: 4}
	if err := hoststore.NewLinks(state).WriteLink(t.Context(), id, link); err != nil {
		t.Fatal(err)
	}
	read, err := hoststore.NewLinks(state).ReadLink(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	before := writes.Load()

	if err := hoststore.NewLinks(state).WriteLink(t.Context(), id, read); err != nil {
		t.Fatal(err)
	}
	read.ServerSeq = 5
	if err := hoststore.NewLinks(state).WriteLink(t.Context(), id, read); err != nil {
		t.Fatal(err)
	}

	if got := writes.Load() - before; got != 1 {
		t.Errorf("writes = %d, want 1: only the changed link", got)
	}
}

func TestLockVault_AllowsOnePassAtATime(t *testing.T) {
	state, _, id := newStateWithCounter(t)
	var inside, overlaps atomic.Int64
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			unlock, err := hoststore.NewLinks(state).LockVault(t.Context(), id)
			if err != nil {
				t.Error(err)
				return
			}
			defer unlock()
			if inside.Add(1) > 1 {
				overlaps.Add(1)
			}
			inside.Add(-1)
		})
	}
	group.Wait()

	if overlaps.Load() != 0 {
		t.Errorf("%d passes ran inside another", overlaps.Load())
	}
}

func TestLockVault_AWaitingPassStopsWithItsContext(t *testing.T) {
	state, _, id := newStateWithCounter(t)
	unlock, err := hoststore.NewLinks(state).LockVault(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := hoststore.NewLinks(state).LockVault(ctx, id); err == nil {
		t.Error("a canceled wait got the vault")
	}
}

func TestCancelAndLock_CancelsActivePassAndWaitsForRelease(t *testing.T) {
	state, _, id := newStateWithCounter(t)
	links := hoststore.NewLinks(state)
	passCtx, unlockPass, err := links.LockPass(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	acquired := make(chan func(), 1)
	go func() {
		unlock, err := links.CancelAndLock(t.Context(), id)
		if err != nil {
			t.Error(err)
			return
		}
		acquired <- unlock
	}()

	select {
	case <-passCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("CancelAndLock did not cancel the active pass")
	}
	if !errors.Is(context.Cause(passCtx), ports.ErrPassCanceled) {
		t.Errorf("cancel cause = %v, want ErrPassCanceled", context.Cause(passCtx))
	}
	select {
	case <-acquired:
		t.Fatal("CancelAndLock acquired the vault before the pass released it")
	case <-time.After(30 * time.Millisecond):
	}

	unlockPass()
	select {
	case unlock := <-acquired:
		unlock()
	case <-time.After(time.Second):
		t.Fatal("CancelAndLock did not acquire the vault after the pass released it")
	}
}

func TestCancelAndLock_CanceledContextLeavesActivePassRunning(t *testing.T) {
	state, _, id := newStateWithCounter(t)
	links := hoststore.NewLinks(state)
	passCtx, unlockPass, err := links.LockPass(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer unlockPass()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := links.CancelAndLock(ctx, id); !errors.Is(err, context.Canceled) {
		t.Fatalf("CancelAndLock(canceled) err = %v, want context.Canceled", err)
	}
	if passCtx.Err() != nil {
		t.Errorf("active pass was canceled by a dead CancelAndLock context: %v", passCtx.Err())
	}
}

func TestForgetVault_DeletesTheShareStatesOfTheVault(t *testing.T) {
	state, _, id := newStateWithCounter(t)
	if err := hoststore.NewLinks(state).WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	if err := hoststore.NewProgress(state).WriteShareStates(t.Context(), id, []share.Progress{{ShareRootID: "aa"}}); err != nil {
		t.Fatal(err)
	}

	if err := hoststore.NewLinks(state).ForgetVault(t.Context(), id); err != nil {
		t.Fatal(err)
	}

	states, err := hoststore.NewProgress(state).ReadShareStates(t.Context(), id)
	if err != nil || len(states) != 0 {
		t.Errorf("share states = %v, %v, want none after the vault is forgotten", states, err)
	}
}
