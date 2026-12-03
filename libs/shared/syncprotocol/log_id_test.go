package syncprotocol_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
)

func TestGetCatalogLogID_IsTheByteOneOnEveryCall(t *testing.T) {
	first := syncprotocol.GetCatalogLogID()
	first[0] = 0xff

	if got := syncprotocol.GetCatalogLogID(); !bytes.Equal(got, []byte{0x01}) {
		t.Errorf("catalog log id = %x after a caller changed an earlier one, want 01", got)
	}
}

func TestGetShareLogID_IsTheByteTwoAndTheShareRootID(t *testing.T) {
	root := bytes.Repeat([]byte{0xab}, 16)

	if got, want := syncprotocol.GetShareLogID(root), append([]byte{0x02}, root...); !bytes.Equal(got, want) {
		t.Errorf("share log id = %x, want %x", got, want)
	}
}
