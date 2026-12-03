package syncprotocol_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
)

func TestCatalogLogIDIsTheByteOne(t *testing.T) {
	t.Parallel()
	if !bytes.Equal(syncprotocol.GetCatalogLogID(), []byte{0x01}) {
		t.Errorf("CatalogLogID = %x, want 01", syncprotocol.GetCatalogLogID())
	}
}

func TestGetShareLogIDPutsTheByteTwoBeforeTheShareRootID(t *testing.T) {
	t.Parallel()
	root := bytes.Repeat([]byte{0x5c}, 16)
	want := append([]byte{0x02}, root...)
	if got := syncprotocol.GetShareLogID(root); !bytes.Equal(got, want) {
		t.Errorf("GetShareLogID() = %x, want %x", got, want)
	}
}

func TestGetShareLogIDDiffersForTwoShareRoots(t *testing.T) {
	t.Parallel()
	first := syncprotocol.GetShareLogID(bytes.Repeat([]byte{0x5c}, 16))
	second := syncprotocol.GetShareLogID(bytes.Repeat([]byte{0x3e}, 16))
	if bytes.Equal(first, second) || bytes.Equal(first, syncprotocol.GetCatalogLogID()) {
		t.Errorf("the log ids %x and %x are not distinct from each other and from the catalog", first, second)
	}
}
