package blobseal_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/blobcipher"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/blobseal"
)

func TestCipher_ResumesFromAnExistingBlobHeader(t *testing.T) {
	key, fileID, salt := [32]byte{1}, [16]byte{2}, [16]byte{3}
	plain := bytes.Repeat([]byte("payload"), 1<<18)
	sealer, err := blobcipher.NewSealer(key, fileID, salt, int64(len(plain)))
	if err != nil {
		t.Fatal(err)
	}
	stored := make([]byte, sealer.StoredSize())
	if n, err := sealer.ReadStoredAt(stored, 0, bytes.NewReader(plain)); err != nil || n != len(stored) {
		t.Fatalf("sealed bytes = %d, %v, want %d", n, err, len(stored))
	}
	const headerSize = 56
	const nextChunk = 1
	header := stored[:headerSize]
	parsed, err := blobcipher.ParseHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	wantStored := blobcipher.GetChunkOffset(parsed.ChunkLog2, nextChunk)
	wantPlain := int64(1)<<parsed.ChunkLog2 - 8

	cipher := blobseal.New()
	storedOffset, plainOffset, isValid := cipher.GetBlobOffsets(header, nextChunk)
	if !isValid || storedOffset != wantStored || plainOffset != wantPlain {
		t.Fatalf("offsets = %d, %d, %v, want %d, %d, true", storedOffset, plainOffset, isValid, wantStored, wantPlain)
	}
	reader, err := cipher.OpenStreamFrom(key, fileID, header, nextChunk, int64(len(plain)), bytes.NewReader(stored[storedOffset:]))
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(resumed, plain[plainOffset:]) {
		t.Fatalf("opened %d bytes, %v, want the exact %d remaining bytes", len(resumed), err, len(plain[plainOffset:]))
	}
}

func TestCipher_ReturnsErrBlobTooLargeForABodyOverTheLimitOfTheServer(t *testing.T) {
	_, err := blobseal.New().Seal(rand.Reader, [32]byte{1}, [16]byte{2}, make([]byte, note.BigFileLimit), false)

	if !errors.Is(err, transfer.ErrBlobTooLarge) {
		t.Errorf("error = %v, want ErrBlobTooLarge", err)
	}
}

func TestCipher_RefusesAStoredHeaderOfTheWrongLength(t *testing.T) {
	cipher := blobseal.New()
	header := []byte{1}
	if _, _, isValid := cipher.GetBlobOffsets(header, 1); isValid {
		t.Fatal("the checkpoint with a short header was accepted")
	}
	_, err := cipher.OpenStreamFrom([32]byte{}, [16]byte{}, header, 1, 0, bytes.NewReader(nil))
	if !errors.Is(err, transfer.ErrCannotOpenBlob) {
		t.Fatalf("error = %v, want ErrCannotOpenBlob", err)
	}
}

func TestCipher_RefusesAHeaderThatDoesNotParse(t *testing.T) {
	cipher := blobseal.New()
	header := make([]byte, 56)
	if _, err := blobcipher.ParseHeader(header); err == nil {
		t.Fatal("a zeroed header parses, want a header that does not")
	}
	if storedOffset, plainOffset, isValid := cipher.GetBlobOffsets(header, 1); isValid || storedOffset != 0 || plainOffset != 0 {
		t.Fatalf("offsets = %d, %d, %v, want 0, 0, false", storedOffset, plainOffset, isValid)
	}
}
