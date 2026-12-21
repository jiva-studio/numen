package hoststore_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
)

func TestGetMovedBytes_AddsUpWhatThePassHasToMoveAndWhatItMoved(t *testing.T) {
	state, _, id := newStateWithCounter(t)
	links := hoststore.NewLinks(state)

	links.AddPendingBytes(id, 30)
	links.AddPendingBytes(id, 20)
	links.AddMovedBytes(id, 10)
	links.AddMovedBytes(id, 15)

	if moved, pending := links.GetMovedBytes(id); moved != 25 || pending != 50 {
		t.Errorf("GetMovedBytes() = (%d, %d), want (25, 50)", moved, pending)
	}
	if moved, pending := links.GetMovedBytes(domain.VaultID("other")); moved != 0 || pending != 0 {
		t.Errorf("GetMovedBytes() of another vault = (%d, %d), want (0, 0)", moved, pending)
	}
}

func TestGetMovedBytes_CountsNoMoreMovedThanThePassHasToMove(t *testing.T) {
	state, _, id := newStateWithCounter(t)
	links := hoststore.NewLinks(state)

	links.AddPendingBytes(id, 10)
	links.AddMovedBytes(id, 25)

	if moved, pending := links.GetMovedBytes(id); moved != 10 || pending != 10 {
		t.Errorf("GetMovedBytes() = (%d, %d), want (10, 10)", moved, pending)
	}
}

func TestGetMovedBytes_StartsAgainWithEachPass(t *testing.T) {
	state, _, id := newStateWithCounter(t)
	links := hoststore.NewLinks(state)
	links.AddPendingBytes(id, 10)
	links.AddMovedBytes(id, 5)

	unlock, err := links.LockVault(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if moved, pending := links.GetMovedBytes(id); moved != 0 || pending != 0 {
		t.Errorf("GetMovedBytes() once the pass holds the vault = (%d, %d), want (0, 0)", moved, pending)
	}
	links.AddPendingBytes(id, 40)
	unlock()
	if moved, pending := links.GetMovedBytes(id); moved != 0 || pending != 0 {
		t.Errorf("GetMovedBytes() once the pass let the vault go = (%d, %d), want (0, 0)", moved, pending)
	}
}
