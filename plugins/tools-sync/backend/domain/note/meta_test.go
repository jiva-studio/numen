package note_test

import (
	"bytes"
	"errors"
	"testing"
	"testing/iotest"

	"golang.org/x/crypto/chacha20poly1305"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
)

func TestSealAndOpenMeta_RoundTripAndVersionByte(t *testing.T) {
	var key [32]byte
	for i := range key {
		key[i] = byte(i + 1)
	}
	vaultID := []byte("vault-1")
	fileID := []byte("file-1")
	want := note.Meta{
		Path:  "notes/hello.md",
		Size:  42,
		MTime: 1700000000,
		Hash:  "abc123",
		Key:   []byte{1, 2, 3, 4},
		Kind:  note.KindMarkdown,
	}

	nonceSrc := bytes.NewReader(bytes.Repeat([]byte{0x09}, chacha20poly1305.NonceSizeX))
	sealed, err := note.SealMeta(nonceSrc, key, vaultID, fileID, want)
	if err != nil {
		t.Fatalf("SealMeta: %v", err)
	}
	if sealed[0] != 0x01 {
		t.Fatalf("version byte = %#x, want 0x01", sealed[0])
	}

	got, err := note.OpenMeta(key, vaultID, fileID, sealed)
	if err != nil {
		t.Fatalf("OpenMeta: %v", err)
	}
	if got.Path != want.Path || got.Size != want.Size || got.MTime != want.MTime ||
		got.Hash != want.Hash || !bytes.Equal(got.Key, want.Key) || got.Kind != want.Kind {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSealMeta_ReturnsErrorWhenNonceReadFails(t *testing.T) {
	var key [32]byte
	readErr := errors.New("random source failed")
	_, err := note.SealMeta(iotest.ErrReader(readErr), key, []byte("v"), []byte("f"), note.Meta{Path: "a.md"})
	if !errors.Is(err, readErr) {
		t.Fatalf("err = %v, want %v", err, readErr)
	}
}

func TestOpenMeta_RejectsInvalidInputs(t *testing.T) {
	var key [32]byte
	for i := range key {
		key[i] = byte(i + 5)
	}
	vaultID := []byte("vault-a")
	fileID := []byte("file-a")
	nonceSrc := bytes.NewReader(bytes.Repeat([]byte{0x03}, chacha20poly1305.NonceSizeX))
	valid, err := note.SealMeta(nonceSrc, key, vaultID, fileID, note.Meta{Path: "a.md"})
	if err != nil {
		t.Fatalf("SealMeta: %v", err)
	}

	t.Run("empty input", func(t *testing.T) {
		if _, err := note.OpenMeta(key, vaultID, fileID, nil); err == nil {
			t.Fatal("expected error for empty sealed data")
		}
	})

	t.Run("shorter than version plus nonce", func(t *testing.T) {
		short := make([]byte, chacha20poly1305.NonceSizeX)
		short[0] = 0x01
		if _, err := note.OpenMeta(key, vaultID, fileID, short); err == nil {
			t.Fatal("expected error for truncated sealed data")
		}
	})

	t.Run("wrong version byte on otherwise valid ciphertext", func(t *testing.T) {
		badVer := append([]byte(nil), valid...)
		badVer[0] = 0x02
		if _, err := note.OpenMeta(key, vaultID, fileID, badVer); err == nil {
			t.Fatal("expected error for wrong version byte")
		}
	})

	t.Run("wrong vault ID fails AAD check", func(t *testing.T) {
		if _, err := note.OpenMeta(key, []byte("vault-b"), fileID, valid); err == nil {
			t.Fatal("expected error for mismatched vault ID")
		}
	})

	t.Run("wrong file ID fails AAD check", func(t *testing.T) {
		if _, err := note.OpenMeta(key, vaultID, []byte("file-b"), valid); err == nil {
			t.Fatal("expected error for mismatched file ID")
		}
	})

	t.Run("wrong key fails authentication", func(t *testing.T) {
		var otherKey [32]byte
		if _, err := note.OpenMeta(otherKey, vaultID, fileID, valid); err == nil {
			t.Fatal("expected error for wrong key")
		}
	})

	t.Run("malformed JSON inside valid ciphertext fails", func(t *testing.T) {
		aead, err := chacha20poly1305.NewX(key[:])
		if err != nil {
			t.Fatal(err)
		}
		nonce := bytes.Repeat([]byte{0x07}, chacha20poly1305.NonceSizeX)
		aad := bytes.Join([][]byte{[]byte("numen-sync/meta/v1"), vaultID, fileID}, nil)
		sealed := append([]byte{0x01}, nonce...)
		sealed = aead.Seal(sealed, nonce, []byte("{not-json"), aad)
		if _, err := note.OpenMeta(key, vaultID, fileID, sealed); err == nil {
			t.Fatal("expected error for invalid JSON payload")
		}
	})
}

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
