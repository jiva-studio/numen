package vaultlink_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

func makeKey(epoch uint32, fill byte) vaultlink.VaultKey {
	return vaultlink.VaultKey{Epoch: epoch, Key: bytes.Repeat([]byte{fill}, 32)}
}

func TestMergeKeys_AddsTheKeysOfTheEpochsTheCatalogLacks(t *testing.T) {
	t.Parallel()

	merged, isMissing := vaultlink.MergeKeys([]vaultlink.VaultKey{makeKey(0, 1)}, []vaultlink.VaultKey{makeKey(0, 1), makeKey(1, 2)})

	if !isMissing || !vaultlink.IsSameKeys(merged, []vaultlink.VaultKey{makeKey(0, 1), makeKey(1, 2)}) {
		t.Errorf("MergeKeys = %v, %v, want the key of epoch 1 added", merged, isMissing)
	}
}

func TestMergeKeys_KeepsTheKeyOfTheCatalogOfAnEpochBothHold(t *testing.T) {
	t.Parallel()
	catalog := []vaultlink.VaultKey{makeKey(0, 1), makeKey(1, 3)}

	merged, isMissing := vaultlink.MergeKeys(catalog, []vaultlink.VaultKey{makeKey(0, 1), makeKey(1, 2)})

	if isMissing || !vaultlink.IsSameKeys(merged, catalog) {
		t.Errorf("MergeKeys = %v, %v, want the keys of the catalog", merged, isMissing)
	}
}

func TestIsSameKeys_TellsAnotherKeyOfTheSameEpochApart(t *testing.T) {
	t.Parallel()

	if vaultlink.IsSameKeys([]vaultlink.VaultKey{makeKey(1, 2)}, []vaultlink.VaultKey{makeKey(1, 3)}) {
		t.Error("IsSameKeys = true for two keys of epoch 1, want false")
	}
}
