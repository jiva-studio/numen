package share_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func TestGetKeyCommitment_IsTheHMACOfTheShareAndTheEpochUnderTheKey(t *testing.T) {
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

func TestOwnerBody_ReadsBackTheChangeOfEachKind(t *testing.T) {
	at := time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC)
	anna := &share.Reader{
		Root: bytes.Repeat([]byte{1}, 32), Box: bytes.Repeat([]byte{2}, 32), Label: "Anna", Fingerprint: "0F3A-11C2",
	}
	for name, body := range map[string]share.OwnerBody{
		"create": {Folder: "Life/Food", Key: bytes.Repeat([]byte{3}, 32), At: at},
		"add":    {Reader: anna, At: at},
		"remove": {Key: bytes.Repeat([]byte{4}, 32), At: at},
		"update": {Folder: "Life/Meals", At: at},
		"close":  {At: at},
	} {
		raw, err := body.Encode()
		if err != nil {
			t.Fatal(err)
		}
		read, err := share.ParseOwnerBody(raw)
		if err != nil {
			t.Fatal(err)
		}
		if read.Folder != body.Folder || !bytes.Equal(read.Key, body.Key) || !read.At.Equal(at) || (read.Reader == nil) != (body.Reader == nil) {
			t.Errorf("%s: body = %+v, want %+v", name, read, body)
		}
		if body.Reader != nil && (!bytes.Equal(read.Reader.Root, anna.Root) || !bytes.Equal(read.Reader.Box, anna.Box) ||
			read.Reader.Label != "Anna" || read.Reader.Fingerprint != anna.Fingerprint) {
			t.Errorf("%s: reader = %+v, want %+v", name, read.Reader, anna)
		}
	}
}

func TestOwnerBody_OfAnAddWithTheLongestNameStaysUnder1KiB(t *testing.T) {
	body := share.OwnerBody{
		Reader: &share.Reader{
			Root: bytes.Repeat([]byte{1}, 32), Box: bytes.Repeat([]byte{2}, 32), Label: strings.Repeat("é", 100),
			Fingerprint: "0F3A-11C2-77D0-91AB-0F3A-11C2-77D0-91AB",
		},
		At: time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC),
	}

	raw, err := body.Encode()

	if err != nil || len(raw) > 1<<10 {
		t.Errorf("the body of an add is %d bytes (error %v), want at most 1 KiB", len(raw), err)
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
		share.ErrShareFull:    "the folder has the most readers (10000)",
		share.ErrShareLogFull: "this folder has had too many sharing changes; stop sharing it and share it again",
	} {
		if got := err.Error(); got != want {
			t.Errorf("text = %q, want %q", got, want)
		}
	}
}
