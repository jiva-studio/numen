package blobcipher_test

import (
	"bytes"
	"crypto/rand"
	"runtime"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/blobcipher"
)

const (
	notesInARow   = 50
	noteSize      = 4 << 10
	bytesPerNote  = 256 << 10
	revisionKeyOf = 7
)

func measureBytesPerCall(call func()) uint64 {
	call()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range notesInARow {
		call()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / notesInARow
}

func TestSealAndOpen_SmallTextNotes_AllocateFarLessThanACompressorEach(t *testing.T) {
	plain := bytes.Repeat([]byte("Shopping list: milk, rice, lentils. "), noteSize/36)
	key, fileID := [32]byte{revisionKeyOf}, [16]byte{revisionKeyOf}
	codec := blobcipher.NewCodec()
	sealed, err := codec.Seal(rand.Reader, key, fileID, plain, true)
	if err != nil {
		t.Fatal(err)
	}

	sealing := measureBytesPerCall(func() {
		if _, err := codec.Seal(rand.Reader, key, fileID, plain, true); err != nil {
			t.Fatal(err)
		}
	})
	opening := measureBytesPerCall(func() {
		if _, err := codec.Open(key, fileID, sealed); err != nil {
			t.Fatal(err)
		}
	})

	if sealing > bytesPerNote {
		t.Errorf("a seal of a 4 KiB note allocates %d bytes, want at most %d", sealing, bytesPerNote)
	}
	if opening > bytesPerNote {
		t.Errorf("an open of a 4 KiB note allocates %d bytes, want at most %d", opening, bytesPerNote)
	}
}
