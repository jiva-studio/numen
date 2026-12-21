package vaultlink

import (
	"bytes"
	"cmp"
	"slices"
)

// MergeKeys returns the keys of the catalog with the keys of this device of the epochs the catalog lacks, by epoch, and
// whether the catalog lacks any. Of an epoch both hold, the key of the catalog is kept, so a vault has one key per epoch.
func MergeKeys(catalog, local []VaultKey) ([]VaultKey, bool) {
	merged := slices.Clone(catalog)
	isMissing := false
	for _, key := range local {
		if !slices.ContainsFunc(catalog, func(one VaultKey) bool { return one.Epoch == key.Epoch }) {
			merged = append(merged, key)
			isMissing = true
		}
	}
	slices.SortStableFunc(merged, func(a, b VaultKey) int { return cmp.Compare(a.Epoch, b.Epoch) })
	return merged, isMissing
}

// IsSameKeys reports whether both lists hold the same keys of the same epochs, in the same order.
func IsSameKeys(a, b []VaultKey) bool {
	return slices.EqualFunc(a, b, func(x, y VaultKey) bool { return x.Epoch == y.Epoch && bytes.Equal(x.Key, y.Key) })
}
