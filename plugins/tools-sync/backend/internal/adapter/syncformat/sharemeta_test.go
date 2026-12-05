package syncformat_test

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"testing/iotest"

	"golang.org/x/crypto/chacha20poly1305"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
)

func newKey(b byte) [32]byte {
	var key [32]byte
	for i := range key {
		key[i] = b
	}
	return key
}

func newMeta() note.Meta {
	return note.Meta{Path: "Dinner/Soup.md", Size: 12, MTime: 1_795_000_000, Hash: "abc", Key: bytes.Repeat([]byte{9}, 32), Kind: note.KindMarkdown}
}

func TestShareMeta_OpensWithTheKeyTheShareTheFileAndTheEpochOnly(t *testing.T) {
	t.Parallel()
	key, shareID, fileID := newKey(1), bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{3}, 16)
	sealed, err := syncformat.New().SealShareMeta(rand.Reader, key, shareID, fileID, 2, newMeta())
	if err != nil {
		t.Fatal(err)
	}

	opened, err := syncformat.New().OpenShareMeta(key, shareID, fileID, 2, sealed)
	if err != nil || opened.Path != "Dinner/Soup.md" || !bytes.Equal(opened.Key, newMeta().Key) {
		t.Fatalf("opened = %+v, error = %v, want the meta that was sealed", opened, err)
	}
	for name, call := range map[string]func() error{
		"another key": func() error {
			_, err := syncformat.New().OpenShareMeta(newKey(9), shareID, fileID, 2, sealed)
			return err
		},
		"another share": func() error {
			_, err := syncformat.New().OpenShareMeta(key, bytes.Repeat([]byte{8}, 16), fileID, 2, sealed)
			return err
		},
		"another file": func() error {
			_, err := syncformat.New().OpenShareMeta(key, shareID, bytes.Repeat([]byte{8}, 16), 2, sealed)
			return err
		},
		"another epoch": func() error { _, err := syncformat.New().OpenShareMeta(key, shareID, fileID, 3, sealed); return err },
		"no bytes":      func() error { _, err := syncformat.New().OpenShareMeta(key, shareID, fileID, 2, nil); return err },
	} {
		if err := call(); !errors.Is(err, share.ErrCannotOpen) {
			t.Errorf("%s: error = %v, want ErrCannotOpen", name, err)
		}
	}
}

func TestSealShareMeta_ShowsNeitherThePathNorTheKeyInTheSealedBytes(t *testing.T) {
	t.Parallel()
	meta := newMeta()
	sealed, err := syncformat.New().SealShareMeta(rand.Reader, newKey(1), bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{3}, 16), 0, meta)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("Soup")) || bytes.Contains(sealed, meta.Key) {
		t.Error("the sealed meta holds the path or the revision key in the clear")
	}
}

func TestSealShareMeta_IsNotOpenedAsTheMetaOfAVault(t *testing.T) {
	t.Parallel()
	key, vaultID, fileID := newKey(1), bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{3}, 16)
	sealed, err := syncformat.New().SealShareMeta(rand.Reader, key, vaultID, fileID, 0, newMeta())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := syncformat.New().OpenVaultMeta(key, vaultID, fileID, sealed); err == nil {
		t.Error("a share meta opened as a vault meta under the same key")
	}
}

func TestBody_OpensWithTheKeyTheShareAndTheEpochOnly(t *testing.T) {
	t.Parallel()
	key, shareID := newKey(1), bytes.Repeat([]byte{2}, 16)
	sealed, err := syncformat.New().SealBody(rand.Reader, key, shareID, 1, share.Body{Name: "Food"})
	if err != nil {
		t.Fatal(err)
	}

	if body, err := syncformat.New().OpenBody(key, shareID, 1, sealed); err != nil || body.Name != "Food" {
		t.Errorf("body = %+v, error = %v, want the name Food", body, err)
	}
	if _, err := syncformat.New().OpenBody(key, shareID, 2, sealed); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("another epoch: error = %v, want ErrCannotOpen", err)
	}
	if _, err := syncformat.New().OpenBody(newKey(7), shareID, 1, sealed); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("another key: error = %v, want ErrCannotOpen", err)
	}
}

func TestPreviousKey_IsOpenedByTheHolderOfTheNewerKey(t *testing.T) {
	t.Parallel()
	older, newer, shareID := newKey(1), newKey(2), bytes.Repeat([]byte{3}, 16)
	sealed, err := syncformat.New().SealPreviousKey(rand.Reader, newer, older, shareID, 3)
	if err != nil {
		t.Fatal(err)
	}

	got, err := syncformat.New().OpenPreviousKey(newer, shareID, 3, sealed)
	if err != nil || got != older {
		t.Fatalf("key = %x, error = %v, want the older key", got, err)
	}
	if _, err := syncformat.New().OpenPreviousKey(older, shareID, 3, sealed); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("the older key opened its own seal: error = %v", err)
	}
	if _, err := syncformat.New().OpenPreviousKey(newer, shareID, 4, sealed); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("another epoch: error = %v, want ErrCannotOpen", err)
	}
}

func sealRaw(t *testing.T, key [32]byte, associated, plain []byte) []byte {
	t.Helper()
	aead, err := chacha20poly1305.NewX(key[:])
	if err != nil {
		t.Fatal(err)
	}
	nonce := bytes.Repeat([]byte{5}, chacha20poly1305.NonceSizeX)
	return aead.Seal(append([]byte{0x01}, nonce...), nonce, plain, associated)
}

func TestOpen_RejectsVersionByteShortInputBadRandomAndBadPlaintext(t *testing.T) {
	t.Parallel()
	key, shareID, fileID := newKey(1), bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{3}, 16)
	boom := errors.New("no randomness")
	if _, err := syncformat.New().SealShareMeta(iotest.ErrReader(boom), key, shareID, fileID, 1, newMeta()); !errors.Is(err, boom) {
		t.Errorf("bad random err = %v, want %v", err, boom)
	}

	sealed, err := syncformat.New().SealShareMeta(rand.Reader, key, shareID, fileID, 2, newMeta())
	if err != nil {
		t.Fatal(err)
	}
	if sealed[0] != 0x01 {
		t.Fatalf("seal version byte = %#x, want 0x01", sealed[0])
	}
	wrongVersion := append([]byte(nil), sealed...)
	wrongVersion[0] = 0x02
	if _, err := syncformat.New().OpenShareMeta(key, shareID, fileID, 2, wrongVersion); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("wrong version err = %v, want ErrCannotOpen", err)
	}
	short := make([]byte, chacha20poly1305.NonceSizeX)
	short[0] = 0x01
	if _, err := syncformat.New().OpenShareMeta(key, shareID, fileID, 2, short); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("short sealed err = %v, want ErrCannotOpen", err)
	}

	metaAAD := bytes.Join([][]byte{[]byte("numen-sync/share-meta/v1"), shareID, fileID, binary.BigEndian.AppendUint32(nil, 2)}, nil)
	badMeta := sealRaw(t, key, metaAAD, []byte("{"))
	if _, err := syncformat.New().OpenShareMeta(key, shareID, fileID, 2, badMeta); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("bad meta json err = %v, want ErrCannotOpen", err)
	}

	bodyAAD := bytes.Join([][]byte{[]byte("numen-sync/share-body/v1"), shareID, binary.BigEndian.AppendUint32(nil, 1)}, nil)
	badBody := sealRaw(t, key, bodyAAD, []byte("{"))
	if _, err := syncformat.New().OpenBody(key, shareID, 1, badBody); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("bad body json err = %v, want ErrCannotOpen", err)
	}
}

func TestPreviousKey_ChecksEpochZeroLengthAndAssociatedData(t *testing.T) {
	t.Parallel()
	older, newer, shareID := newKey(1), newKey(2), bytes.Repeat([]byte{3}, 16)
	if _, err := syncformat.New().SealPreviousKey(rand.Reader, newer, older, shareID, 0); err == nil {
		t.Error("SealPreviousKey epoch 0 must fail")
	}
	if _, err := syncformat.New().OpenPreviousKey(newer, shareID, 0, nil); err == nil || errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("OpenPreviousKey epoch 0 err = %v, want non-ErrCannotOpen error", err)
	}

	aad := bytes.Join([][]byte{[]byte("numen-sync/share-prevkey/v1"), shareID, binary.BigEndian.AppendUint32(nil, 2)}, nil)
	frozen := sealRaw(t, newer, aad, older[:])
	got, err := syncformat.New().OpenPreviousKey(newer, shareID, 3, frozen)
	if err != nil || got != older {
		t.Fatalf("OpenPreviousKey with frozen AAD = %x, %v, want %x", got, err, older)
	}
	shortKey := sealRaw(t, newer, aad, []byte("too-short"))
	if _, err := syncformat.New().OpenPreviousKey(newer, shareID, 3, shortKey); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("short previous key err = %v, want ErrCannotOpen", err)
	}
}

func TestSealShareMeta_PadsTheMetadataToAMultipleOf64Bytes(t *testing.T) {
	t.Parallel()
	key, shareID, fileID := newKey(1), bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{3}, 16)
	overhead := 1 + chacha20poly1305.NonceSizeX + chacha20poly1305.Overhead
	for _, path := range []string{"a.md", "Dinner/Soup.md", strings.Repeat("deep/", 40) + "note.md"} {
		meta := newMeta()
		meta.Path = path
		sealed, err := syncformat.New().SealShareMeta(rand.Reader, key, shareID, fileID, 2, meta)
		if err != nil {
			t.Fatal(err)
		}
		if (len(sealed)-overhead)%64 != 0 {
			t.Errorf("path %q: sealed length %d is not a multiple of 64 plus %d", path, len(sealed), overhead)
		}
		opened, err := syncformat.New().OpenShareMeta(key, shareID, fileID, 2, sealed)
		if err != nil || opened.Path != path || !bytes.Equal(opened.Key, meta.Key) {
			t.Errorf("path %q: opened %+v, %v", path, opened, err)
		}
	}
}

func TestSealShareMeta_LengthIsEqualWithinOneBucket(t *testing.T) {
	t.Parallel()
	key, shareID, fileID := newKey(1), bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{3}, 16)
	lengths := map[int]bool{}
	for _, path := range []string{"Soup.md", "Dinner/Soup.md"} {
		meta := newMeta()
		meta.Path = path
		sealed, err := syncformat.New().SealShareMeta(rand.Reader, key, shareID, fileID, 2, meta)
		if err != nil {
			t.Fatal(err)
		}
		lengths[len(sealed)] = true
	}
	if len(lengths) != 1 {
		t.Errorf("sealed lengths differ within one bucket: %v", lengths)
	}
}
