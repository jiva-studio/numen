package vaultlink_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

func TestGetLastEntry_ReturnsLatestMatchingEntry(t *testing.T) {
	idA := bytes.Repeat([]byte{0x01}, 16)
	idB := bytes.Repeat([]byte{0x02}, 16)
	e1 := &vaultlink.CatalogEntry{Version: 1, VaultID: idA}
	e2 := &vaultlink.CatalogEntry{Version: 2, VaultID: idB}
	e3 := &vaultlink.CatalogEntry{Version: 3, VaultID: idA}

	if got := vaultlink.GetLastEntry([]*vaultlink.CatalogEntry{e1, e2, e3}, idA); got != e3 {
		t.Fatalf("got %v, want e3", got)
	}
	if got := vaultlink.GetLastEntry([]*vaultlink.CatalogEntry{e1, e2, e3}, idB); got != e2 {
		t.Fatalf("got %v, want e2", got)
	}
	if got := vaultlink.GetLastEntry([]*vaultlink.CatalogEntry{e1, e2}, bytes.Repeat([]byte{0x03}, 16)); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}
