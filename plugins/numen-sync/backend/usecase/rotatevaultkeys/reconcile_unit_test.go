package rotatevaultkeys

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
)

// rotateThenRestore gives the vault of f its key of epoch 1 and then drops the entry of that key from the catalog, as a
// server restored from a backup made before the rotation does. It returns the keys of the vault on this device.
func (f *rotateThenRestore) run(t *testing.T) []vaultlink.VaultKey {
	t.Helper()
	if rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context()); err != nil || rotated != 1 {
		t.Fatalf("rotated = %d, %v; want the key of epoch 1", rotated, err)
	}
	f.catalog.entries = f.catalog.entries[:1]
	return f.readLocalKeys(t)
}

type rotateThenRestore struct{ *rotateFixture }

func (f *rotateFixture) readLocalKeys(t *testing.T) []vaultlink.VaultKey {
	t.Helper()
	keys, err := vaultlink.OpenKeys(t.Context(), f.crypto, f.links.links["v1"])
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func (f *rotateFixture) readLastKeys(t *testing.T) []vaultlink.VaultKey {
	t.Helper()
	last := f.catalog.entries[len(f.catalog.entries)-1]
	plain, err := f.crypto.OpenData(t.Context(), vaultlink.GetCatalogContext(last.VaultID, last.Version), last.EncryptedBody)
	if err != nil {
		t.Fatal(err)
	}
	body, err := syncformat.NewCatalogBodies().ParseCatalogBody(plain)
	if err != nil {
		t.Fatal(err)
	}
	return body.GetKeys()
}

func TestReconcileVaultKeys_AppendsAgainTheKeyARestoredServerLost(t *testing.T) {
	t.Parallel()
	f := rotateThenRestore{newRotateFixture(t, 1)}
	local := f.run(t)

	isChanged, err := NewReconcileVaultKeys(f.deps()).Execute(t.Context(), "v1")

	if err != nil || isChanged {
		t.Fatalf("reconcile = changed %v, %v; want the keys of this device kept", isChanged, err)
	}
	if len(f.catalog.entries) != 2 || !vaultlink.IsSameKeys(f.readLastKeys(t), local) {
		t.Errorf("catalog has %d entries with keys %v, want the keys of this device %v appended again", len(f.catalog.entries), f.readLastKeys(t), local)
	}
}

func TestReconcileVaultKeys_TakesTheKeyOfTheCatalogOfAnEpochAnotherDeviceRotated(t *testing.T) {
	t.Parallel()
	f := rotateThenRestore{newRotateFixture(t, 1)}
	f.run(t)
	other := []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 1, Key: bytes.Repeat([]byte{0x55}, keySize)}}
	f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0, Keys: other}, false)

	isChanged, err := NewReconcileVaultKeys(f.deps()).Execute(t.Context(), "v1")

	if err != nil || !isChanged {
		t.Fatalf("reconcile = changed %v, %v; want the key of the catalog taken", isChanged, err)
	}
	if len(f.catalog.entries) != 2 || !vaultlink.IsSameKeys(f.readLocalKeys(t), other) {
		t.Errorf("catalog has %d entries, keys of this device %v; want the keys of the catalog %v and no entry appended", len(f.catalog.entries), f.readLocalKeys(t), other)
	}
}

func TestReconcileVaultKeys_LeavesKeysTheCatalogHolds(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	if _, err := NewRotateVaultKeys(f.deps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	local := f.readLocalKeys(t)

	isChanged, err := NewReconcileVaultKeys(f.deps()).Execute(t.Context(), "v1")

	if err != nil || isChanged || len(f.catalog.entries) != 2 || !vaultlink.IsSameKeys(f.readLocalKeys(t), local) {
		t.Errorf("reconcile = changed %v, %v, %d entries; want nothing changed", isChanged, err, len(f.catalog.entries))
	}
}

func TestReconcileVaultKeys_AppendsOnTheEntryAnotherDeviceAppendedFirst(t *testing.T) {
	t.Parallel()
	f := rotateThenRestore{newRotateFixture(t, 1)}
	local := f.run(t)
	isFirst := true
	f.catalog.appendFn = func(entry *vaultlink.CatalogEntry) (bool, error) {
		if isFirst {
			isFirst = false
			f.addSignedEntry(t, []byte("another vault id"), vaultlink.CatalogBody{LocalID: "v2", Name: "Other", Key: f.key0}, true)
			return false, nil
		}
		f.catalog.entries = append(f.catalog.entries, entry)
		return true, nil
	}

	isChanged, err := NewReconcileVaultKeys(f.deps()).Execute(t.Context(), "v1")

	if err != nil || isChanged || len(f.catalog.entries) != 3 || !vaultlink.IsSameKeys(f.readLastKeys(t), local) {
		t.Errorf("reconcile = changed %v, %v, %d entries; want the keys appended after the entry of the other device", isChanged, err, len(f.catalog.entries))
	}
}
