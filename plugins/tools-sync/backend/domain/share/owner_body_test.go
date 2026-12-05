package share_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func TestGetKeyCommitment_IsTheHMACOfTheShareAndTheEpochWithTheKey(t *testing.T) {
	var key [32]byte
	for i := range key {
		key[i] = byte(i + 1)
	}
	shareID := bytes.Repeat([]byte{7}, 16)

	got := share.GetKeyCommitment(key, shareID, 3)

	if want := "c6108d160565240b7243873aa728275c3c39e4830d26b1999c90b142482c142d"; hex.EncodeToString(got[:]) != want {
		t.Errorf("commitment = %x, want %s", got, want)
	}
	for name, other := range map[string][32]byte{
		"another key":   share.GetKeyCommitment(newKey(9), shareID, 3),
		"another share": share.GetKeyCommitment(key, bytes.Repeat([]byte{8}, 16), 3),
		"another epoch": share.GetKeyCommitment(key, shareID, 4),
	} {
		if other == got {
			t.Errorf("%s gives the same commitment", name)
		}
	}
}

func TestCheckReader_RefusesANameOver200Bytes(t *testing.T) {
	root := bytes.Repeat([]byte{3}, 32)
	for name, c := range map[string]struct {
		label       string
		isConfirmed bool
		want        error
	}{
		"200 ASCII bytes":      {label: strings.Repeat("a", 200)},
		"200 bytes of UTF-8":   {label: strings.Repeat("é", 100)},
		"201 ASCII bytes":      {label: strings.Repeat("a", 201), want: share.ErrLabelTooLong},
		"202 bytes of UTF-8":   {label: strings.Repeat("é", 101), want: share.ErrLabelTooLong},
		"201 bytes, confirmed": {label: strings.Repeat("a", 201), isConfirmed: true, want: share.ErrLabelTooLong},
	} {
		if err := share.CheckReader(nil, root, c.label, c.isConfirmed); !errors.Is(err, c.want) {
			t.Errorf("%s: error = %v, want %v", name, err, c.want)
		}
	}
	if got := share.ErrLabelTooLong.Error(); got != "the name is too long" {
		t.Errorf("text = %q, want %q", got, "the name is too long")
	}
}

func TestShareErrors_NameTheMostReadersAndTheFullLog(t *testing.T) {
	for err, want := range map[error]string{
		share.ErrShareFull:    "the folder has the most readers (10,000)",
		share.ErrShareLogFull: "this folder has had too many sharing changes; stop sharing it and share it again",
	} {
		if got := err.Error(); got != want {
			t.Errorf("text = %q, want %q", got, want)
		}
	}
}
