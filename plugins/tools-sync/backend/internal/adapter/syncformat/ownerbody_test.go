package syncformat_test

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
)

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
		raw, err := syncformat.New().EncodeOwnerBody(body)
		if err != nil {
			t.Fatal(err)
		}
		read, err := syncformat.New().ParseOwnerBody(raw)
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

func TestOwnerBody_OfAnAddWithTheLongestNameIsAtMost1KiB(t *testing.T) {
	body := share.OwnerBody{
		Reader: &share.Reader{
			Root: bytes.Repeat([]byte{1}, 32), Box: bytes.Repeat([]byte{2}, 32), Label: strings.Repeat("é", 100),
			Fingerprint: "0F3A-11C2-77D0-91AB-0F3A-11C2-77D0-91AB",
		},
		At: time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC),
	}

	raw, err := syncformat.New().EncodeOwnerBody(body)

	if err != nil || len(raw) > 1<<10 {
		t.Errorf("the body of an add is %d bytes (error %v), want at most 1 KiB", len(raw), err)
	}
}

func TestKeys_RoundTripJSON(t *testing.T) {
	t.Parallel()
	keys := share.Keys{}.Add(0, newKey(1)).Add(2, newKey(4))
	raw, err := syncformat.New().EncodeKeys(keys)
	if err != nil {
		t.Fatalf("Encode() error = %v", err)
	}
	parsed, err := syncformat.New().ParseKeys(raw)
	if err != nil {
		t.Fatalf("ParseKeys() error = %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("ParseKeys() len = %d, want 2", len(parsed))
	}
	if got, ok := parsed.Get(2); !ok || got != newKey(4) {
		t.Errorf("parsed.Get(2) = (%x, %v), want key 4", got, ok)
	}

	_, err = syncformat.New().ParseKeys([]byte("{bad"))
	if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); !ok || syntaxErr == nil {
		t.Errorf("ParseKeys(invalid) error = %v, want wrapped *json.SyntaxError", err)
	}
}

func TestOpenOwnerPosition_OpensThePositionOnlyWithItsKeyForItsShare(t *testing.T) {
	shareID, key := bytes.Repeat([]byte{0x31}, 16), newKey(5)
	position := share.OwnerPosition{Version: 3, HeadID: [32]byte{9}, Folder: "Food", Keys: share.Keys{}.Add(0, newKey(1))}
	sealed, err := syncformat.New().SealOwnerPosition(rand.Reader, key, shareID, position)
	if err != nil {
		t.Fatal(err)
	}

	opened, err := syncformat.New().OpenOwnerPosition(key, shareID, sealed)

	if err != nil || opened.Version != 3 || opened.HeadID != position.HeadID || opened.Folder != "Food" || len(opened.Keys) != 1 {
		t.Fatalf("position = %+v, error = %v, want %+v", opened, err, position)
	}
	if _, err := syncformat.New().OpenOwnerPosition(newKey(6), shareID, sealed); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("open with another key: error = %v, want ErrCannotOpen", err)
	}
	if _, err := syncformat.New().OpenOwnerPosition(key, bytes.Repeat([]byte{0x32}, 16), sealed); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("open for another share: error = %v, want ErrCannotOpen", err)
	}
}

func TestParseOwnerBody_WrapsTheSyntaxErrorOfBadJSON(t *testing.T) {
	t.Parallel()
	_, err := syncformat.New().ParseOwnerBody([]byte("{bad"))
	if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); !ok || syntaxErr == nil {
		t.Errorf("ParseOwnerBody(invalid) error = %v, want wrapped *json.SyntaxError", err)
	}
}
