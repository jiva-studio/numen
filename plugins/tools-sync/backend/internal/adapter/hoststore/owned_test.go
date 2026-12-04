package hoststore_test

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func sealOwnedShare(t *testing.T, keys identity.AccountKeys, shareID []byte, position share.OwnerPosition) share.OwnedShare {
	t.Helper()
	key := [32]byte(bytes.Repeat([]byte{0x6b}, 32))
	sealedKey, err := identity.SealToAccountBox(rand.Reader, keys.BoxPublicKey(), share.PluginID, share.GetOwnerStateContext(shareID), key[:])
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := share.SealOwnerPosition(rand.Reader, key, shareID, position)
	if err != nil {
		t.Fatal(err)
	}
	return share.OwnedShare{
		ShareRootID: hex.EncodeToString(shareID), Version: position.Version, HeadID: position.HeadID[:], Key: sealedKey, Sealed: sealed,
	}
}

func TestWriteOwnedShares_KeepsASealedStateThatAnotherStateOpens(t *testing.T) {
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	first, second := hosttest.CreateOnDisk(t, "first", nil), hosttest.CreateOnDisk(t, "second", nil)
	shareID := bytes.Repeat([]byte{7}, 16)
	position := share.OwnerPosition{
		VaultID: bytes.Repeat([]byte{5}, 16), Version: 4, HeadID: [32]byte{9}, Epoch: 1, Folder: "Life/Food",
		Keys: share.Keys{}.Add(0, [32]byte{1}).Add(1, [32]byte{2}),
		Readers: []share.Reader{{
			Root: bytes.Repeat([]byte{3}, 32), Box: bytes.Repeat([]byte{4}, 32), Label: "Anna", Fingerprint: "0F3A-11C2",
			AddedAt: time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC), RemovedAt: time.Time{},
		}},
		IsClosed: false,
	}
	if err := hoststore.NewAccount(newState(first, second)).WriteOwnedShares(t.Context(), []share.OwnedShare{sealOwnedShare(t, keys, shareID, position)}); err != nil {
		t.Fatal(err)
	}

	rows, err := hoststore.NewAccount(hoststore.New(synctest.Host{Root: first})).ReadOwnedShares(t.Context())
	if err != nil || len(rows) != 1 || rows[0].Version != 4 || rows[0].ShareRootID != hex.EncodeToString(shareID) {
		t.Fatalf("rows = %+v, error = %v, want the row of the share at version 4", rows, err)
	}
	key, err := keys.OpenSealedBox(syncprotocol.SignInPluginID, share.GetOwnerStateContext(shareID), rows[0].Key)
	if err != nil || len(key) != 32 {
		t.Fatalf("key = %x, error = %v, want the 32-byte key of the state", key, err)
	}
	read, err := share.OpenOwnerPosition([32]byte(key), shareID, rows[0].Sealed)
	if err != nil {
		t.Fatal(err)
	}
	if read.Version != 4 || read.HeadID != position.HeadID || read.Folder != "Life/Food" || len(read.Keys) != 2 ||
		len(read.Readers) != 1 || !bytes.Equal(read.Readers[0].Box, position.Readers[0].Box) {
		t.Errorf("position = %+v, want %+v", read, position)
	}
	if _, err := keys.OpenSealedBox(syncprotocol.SignInPluginID, share.GetOwnerStateContext(bytes.Repeat([]byte{8}, 16)), rows[0].Key); err == nil {
		t.Error("the key of the state of a share opened under the context of another share")
	}
}

func TestWriteOwnedShares_KeepsTheRowOfAHigherVersionAndTheRowsOfOtherShares(t *testing.T) {
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	state := newState(hosttest.CreateOnDisk(t, "first", nil))
	food, books := bytes.Repeat([]byte{7}, 16), bytes.Repeat([]byte{8}, 16)
	newer := sealOwnedShare(t, keys, food, share.OwnerPosition{Version: 6, HeadID: [32]byte{6}})
	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), []share.OwnedShare{newer, sealOwnedShare(t, keys, books, share.OwnerPosition{Version: 2})}); err != nil {
		t.Fatal(err)
	}

	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), []share.OwnedShare{sealOwnedShare(t, keys, food, share.OwnerPosition{Version: 5})}); err != nil {
		t.Fatal(err)
	}

	rows, err := hoststore.NewAccount(state).ReadOwnedShares(t.Context())
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v, error = %v, want the rows of both shares", rows, err)
	}
	for _, row := range rows {
		if row.ShareRootID == hex.EncodeToString(food) && row.Version != 6 {
			t.Errorf("the row of Food is at version %d, want 6: a pass that followed less does not take it back", row.Version)
		}
	}
}
