package note_test

import (
	"bytes"
	"errors"
	"testing"
	"testing/iotest"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
)

func TestNewID_ReadsRequestedBytesAndPropagatesError(t *testing.T) {
	want := []byte{0x11, 0x22, 0x33, 0x44}
	got, err := note.NewID(bytes.NewReader(want), len(want))
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %x, want %x", got, want)
	}

	readErr := errors.New("short entropy")
	if _, err := note.NewID(iotest.ErrReader(readErr), 16); !errors.Is(err, readErr) {
		t.Fatalf("err = %v, want %v", err, readErr)
	}
}
