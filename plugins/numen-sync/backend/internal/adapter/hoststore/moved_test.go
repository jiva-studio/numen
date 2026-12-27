package hoststore_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
)

func TestGetMovedBytes_AddsUpWhatThePassHasToMoveAndWhatItMoved(t *testing.T) {
	state, _ := newVault()
	links := hoststore.NewLinks(state)

	links.AddPendingBytes(vaultID, 30)
	links.AddPendingBytes(vaultID, 20)
	links.AddMovedBytes(vaultID, 10)
	links.AddMovedBytes(vaultID, 15)

	if moved, pending := links.GetMovedBytes(vaultID); moved != 25 || pending != 50 {
		t.Errorf("GetMovedBytes() = (%d, %d), want (25, 50)", moved, pending)
	}
	if moved, pending := links.GetMovedBytes(domain.VaultID("other")); moved != 0 || pending != 0 {
		t.Errorf("GetMovedBytes() of another vault = (%d, %d), want (0, 0)", moved, pending)
	}
}

func TestGetMovedBytes_CountsNoMoreMovedThanThePassHasToMove(t *testing.T) {
	state, _ := newVault()
	links := hoststore.NewLinks(state)

	links.AddPendingBytes(vaultID, 10)
	links.AddMovedBytes(vaultID, 25)

	if moved, pending := links.GetMovedBytes(vaultID); moved != 10 || pending != 10 {
		t.Errorf("GetMovedBytes() = (%d, %d), want (10, 10)", moved, pending)
	}
}

func TestGetMovedBytes_StartsAgainWithEachPass(t *testing.T) {
	state, _ := newVault()
	links := hoststore.NewLinks(state)
	links.AddPendingBytes(vaultID, 10)
	links.AddMovedBytes(vaultID, 5)

	unlock, err := links.LockVault(t.Context(), vaultID)
	if err != nil {
		t.Fatal(err)
	}
	if moved, pending := links.GetMovedBytes(vaultID); moved != 0 || pending != 0 {
		t.Errorf("GetMovedBytes() once the pass holds the vault = (%d, %d), want (0, 0)", moved, pending)
	}
	links.AddPendingBytes(vaultID, 40)
	unlock()
	if moved, pending := links.GetMovedBytes(vaultID); moved != 0 || pending != 0 {
		t.Errorf("GetMovedBytes() once the pass let the vault go = (%d, %d), want (0, 0)", moved, pending)
	}
}
