package hoststore_test

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func getSealedState() []byte { return bytes.Repeat([]byte{0x5a}, 80) }

func sealOwnedShare(t *testing.T, keys identity.AccountKeys, shareID []byte, version uint64) share.OwnedShare {
	t.Helper()
	key := bytes.Repeat([]byte{0x6b}, 32)
	sealedKey, err := identity.SealToAccountBox(rand.Reader, keys.BoxPublicKey(), share.PluginID, share.GetOwnerStateContext(shareID), key)
	if err != nil {
		t.Fatal(err)
	}
	return share.OwnedShare{ShareRootID: hex.EncodeToString(shareID), Version: version, HeadID: []byte{byte(version & 0xff)}, Key: sealedKey, Sealed: getSealedState()}
}

func TestWriteOwnedShares_KeepsASealedStateThatAnotherStateOpens(t *testing.T) {
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	first, second := hosttest.CreateOnDisk(t, "first", nil), hosttest.CreateOnDisk(t, "second", nil)
	shareID := bytes.Repeat([]byte{7}, 16)
	if err := hoststore.NewAccount(newState(first, second)).WriteOwnedShares(t.Context(), []share.OwnedShare{sealOwnedShare(t, keys, shareID, 4)}); err != nil {
		t.Fatal(err)
	}

	rows, err := hoststore.NewAccount(hoststore.New(synctest.Host{Root: first})).ReadOwnedShares(t.Context())
	if err != nil || len(rows) != 1 || rows[0].Version != 4 || rows[0].ShareRootID != hex.EncodeToString(shareID) {
		t.Fatalf("rows = %+v, error = %v, want the row of the share at version 4", rows, err)
	}
	key, err := keys.OpenSealedBox(accountprotocol.SignInPluginID, share.GetOwnerStateContext(shareID), rows[0].Key)
	if err != nil || len(key) != 32 {
		t.Fatalf("key = %x, error = %v, want the 32-byte key of the state", key, err)
	}
	if !bytes.Equal(rows[0].Sealed, getSealedState()) {
		t.Errorf("sealed = %x, want %x", rows[0].Sealed, getSealedState())
	}
	if _, err := keys.OpenSealedBox(accountprotocol.SignInPluginID, share.GetOwnerStateContext(bytes.Repeat([]byte{8}, 16)), rows[0].Key); err == nil {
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
	newer := sealOwnedShare(t, keys, food, 6)
	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), []share.OwnedShare{newer, sealOwnedShare(t, keys, books, 2)}); err != nil {
		t.Fatal(err)
	}

	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), []share.OwnedShare{sealOwnedShare(t, keys, food, 5)}); err != nil {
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
