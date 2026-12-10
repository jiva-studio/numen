package credfile

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/chacha20poly1305"

	domainkeyfile "github.com/jiva-studio/numen/libs/core/kernel/domain/keyfile"
)

type emptyPassphraseSource struct{}

func (emptyPassphraseSource) GetPassphrase(context.Context) (string, error) {
	return "", nil
}

type fixedPassphraseSource struct{ value string }

func (f fixedPassphraseSource) GetPassphrase(context.Context) (string, error) {
	return f.value, nil
}

func newFastTestStore(dir string) *Store {
	store := New(dir, func(ctx context.Context, _ time.Duration) error { return ctx.Err() })
	store.kdf = kdfParams{memoryKiB: minKDFMemoryKiB, time: 1, threads: 1}
	return store
}

func TestGetPassphraseEmpty(t *testing.T) {
	store := newFastTestStore(t.TempDir())
	store.UsePassphrase(emptyPassphraseSource{})
	if _, err := store.getPassphrase(t.Context()); !errors.Is(err, errEmptyPassphrase) {
		t.Errorf("getPassphrase(empty) = %v, want errEmptyPassphrase", err)
	}
}

func TestGetKDFParamsDefault(t *testing.T) {
	if got, want := getKDFParams(kdfParams{}), getDefaultKDFParams(); got != want {
		t.Errorf("getKDFParams() = %+v, want %+v", got, want)
	}
}

func TestRemoveFromFileUnsetMode(t *testing.T) {
	store := newFastTestStore(t.TempDir())
	if err := os.MkdirAll(filepath.Dir(store.GetPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.GetPath(), []byte(`{"alpha":"1","beta":"2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(t.Context(), "alpha"); err != nil {
		t.Fatalf("Remove() = %v, want nil", err)
	}
	got, err := store.readEntries(t.Context())
	if err != nil {
		t.Fatalf("readEntries() = %v", err)
	}
	if _, ok := got["alpha"]; ok {
		t.Error("alpha was not removed")
	}
	if got["beta"] != "2" {
		t.Errorf("beta = %q, want %q", got["beta"], "2")
	}
}

func TestDecryptEntriesEdgeCases(t *testing.T) {
	t.Run("truncated payload", func(t *testing.T) {
		if _, err := decryptEntries([]byte(encryptedMagic), "pass"); !errors.Is(err, ErrBadEncryptedFile) {
			t.Errorf("decryptEntries(short) = %v, want ErrBadEncryptedFile", err)
		}
	})

	t.Run("decrypted payload is not valid json", func(t *testing.T) {
		params := kdfParams{memoryKiB: minKDFMemoryKiB, time: 1, threads: 1}
		salt := make([]byte, saltSize)
		nonce := make([]byte, chacha20poly1305.NonceSizeX)
		header := writeHeader(params, salt)
		aead, err := chacha20poly1305.NewX(deriveKey("pass", salt, params))
		if err != nil {
			t.Fatal(err)
		}
		raw := aead.Seal(slices.Concat(header, nonce), nonce, []byte("not-json"), header)
		if _, err := decryptEntries(raw, "pass"); !errors.Is(err, ErrBadEncryptedFile) {
			t.Errorf("decryptEntries(non-json) = %v, want ErrBadEncryptedFile", err)
		}
	})
}

func TestCredentialsFileClassificationAndWriteErrors(t *testing.T) {
	dir := t.TempDir()
	store := newFastTestStore(dir)

	if isFileEncrypted(store.GetPath()) {
		t.Fatal("isFileEncrypted() = true before file exists")
	}
	if store.IsPlaintext() {
		t.Fatal("IsPlaintext() = true before file exists")
	}

	store.UsePlaintext()
	if err := store.Write(t.Context(), "first", "v1"); err != nil {
		t.Fatal(err)
	}
	if isFileEncrypted(store.GetPath()) {
		t.Fatal("isFileEncrypted() = true for plaintext file")
	}
	if !store.IsPlaintext() {
		t.Fatal("IsPlaintext() = false for plaintext file")
	}

	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := newFastTestStore(blocker).writeEntries(t.Context(), map[string]string{"a": "b"}, domainkeyfile.Plaintext); err == nil {
		t.Fatal("writeEntries() succeeded when parent path is a file")
	}

	dirAsFile := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirAsFile, "credentials", "credentials.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := newFastTestStore(dirAsFile).writeEntries(t.Context(), map[string]string{"a": "b"}, domainkeyfile.Plaintext); err == nil {
		t.Fatal("writeEntries() succeeded when credentials file path is a directory")
	}
}

func TestLeftoverStateTracksPassphrase(t *testing.T) {
	dir := t.TempDir()
	store := newFastTestStore(dir)
	store.UsePassphrase(fixedPassphraseSource{value: "secret"})

	if st := store.GetLeftoverState(); st != (domainkeyfile.State{}) {
		t.Fatalf("GetLeftoverState(no file) = %+v, want zero", st)
	}
	if err := store.Write(t.Context(), "k1", "v1"); err != nil {
		t.Fatal(err)
	}
	if st := store.GetLeftoverState(); st != (domainkeyfile.State{}) {
		t.Fatalf("GetLeftoverState(unlocked) = %+v, want zero", st)
	}

	store.UsePassphrase(fixedPassphraseSource{value: "secret"})
	wantLocked := domainkeyfile.State{IsInUse: true, Mode: domainkeyfile.Passphrase, IsLocked: true}
	if st := store.GetLeftoverState(); st != wantLocked {
		t.Fatalf("GetLeftoverState(locked) = %+v, want %+v", st, wantLocked)
	}

	store.UsePlaintext()
	if st := store.GetLeftoverState(); st != (domainkeyfile.State{}) {
		t.Fatalf("GetLeftoverState(plaintext mode) = %+v, want zero", st)
	}
}

func TestEncryptedFileHeaderFormatAndKDFBounds(t *testing.T) {
	defaults := getDefaultKDFParams()
	if defaults.memoryKiB != 64*1024 || defaults.time != 3 || defaults.threads != 1 {
		t.Fatalf("getDefaultKDFParams() = %+v, want {65536 3 1}", defaults)
	}

	salt := bytes.Repeat([]byte{0xab}, saltSize)
	header := writeHeader(kdfParams{memoryKiB: 0x00010203, time: 5, threads: 2}, salt)
	if len(header) != 32 {
		t.Fatalf("len(header) = %d, want 32", len(header))
	}
	if header[len(encryptedMagic)] != 1 {
		t.Fatalf("header version = %d, want 1", header[len(encryptedMagic)])
	}

	gotParams, gotSalt, err := readHeader(header)
	if err != nil {
		t.Fatalf("readHeader(valid) = %v", err)
	}
	if gotParams != (kdfParams{memoryKiB: 0x00010203, time: 5, threads: 2}) {
		t.Fatalf("params = %+v, want {66051 5 2}", gotParams)
	}
	if len(gotSalt) != 16 || !bytes.Equal(gotSalt, salt) {
		t.Fatalf("salt len = %d, match = %v", len(gotSalt), bytes.Equal(gotSalt, salt))
	}

	badMagic := append([]byte(nil), header...)
	badMagic[0] = 'X'
	if _, _, err := readHeader(badMagic); !errors.Is(err, ErrBadEncryptedFile) {
		t.Fatalf("readHeader(bad magic) = %v, want ErrBadEncryptedFile", err)
	}

	validCases := []kdfParams{
		{memoryKiB: 8, time: 1, threads: 1},
		{memoryKiB: 256 * 1024, time: 10, threads: 4},
	}
	for _, tc := range validCases {
		h := writeHeader(tc, salt)
		if _, _, err := readHeader(h); err != nil {
			t.Errorf("readHeader(%+v) = %v, want nil", tc, err)
		}
	}

	invalidCases := []kdfParams{
		{memoryKiB: 7, time: 1, threads: 1},
		{memoryKiB: 256*1024 + 1, time: 1, threads: 1},
		{memoryKiB: 8, time: 0, threads: 1},
		{memoryKiB: 8, time: 11, threads: 1},
		{memoryKiB: 8, time: 1, threads: 0},
		{memoryKiB: 8, time: 1, threads: 5},
	}
	for _, tc := range invalidCases {
		h := writeHeader(tc, salt)
		if _, _, err := readHeader(h); !errors.Is(err, ErrBadEncryptedFile) {
			t.Errorf("readHeader(%+v) = %v, want ErrBadEncryptedFile", tc, err)
		}
	}
}

func TestDecryptEntriesMinimumLengthBoundary(t *testing.T) {
	salt := bytes.Repeat([]byte{0x11}, saltSize)
	header := writeHeader(kdfParams{memoryKiB: minKDFMemoryKiB, time: 1, threads: 1}, salt)
	minLen := headerSize + chacha20poly1305.NonceSizeX + chacha20poly1305.Overhead

	tooShort := make([]byte, minLen-1)
	copy(tooShort, header)
	if _, err := decryptEntries(tooShort, "secret"); !errors.Is(err, ErrBadEncryptedFile) {
		t.Fatalf("decryptEntries(len=%d) = %v, want ErrBadEncryptedFile", len(tooShort), err)
	}

	exactMin := make([]byte, minLen)
	copy(exactMin, header)
	if _, err := decryptEntries(exactMin, "secret"); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("decryptEntries(len=%d) = %v, want ErrWrongPassphrase", len(exactMin), err)
	}
}

func TestAChangedHeaderDoesNotOpenTheFile(t *testing.T) {
	entries := map[string]string{"seed": "value"}
	params := kdfParams{memoryKiB: minKDFMemoryKiB, time: 1, threads: 1}
	for name, offset := range map[string]int{"the salt": headerSize - 1, "the memory cost": len(encryptedMagic) + 4, "the time cost": len(encryptedMagic) + 8} {
		t.Run(name, func(t *testing.T) {
			raw, err := encryptEntries(entries, "passphrase", params)
			if err != nil {
				t.Fatal(err)
			}
			raw[offset] ^= 0x01
			if _, err := decryptEntries(raw, "passphrase"); err == nil {
				t.Error("a file with a changed header was opened")
			}
		})
	}
}

func TestAChangedVersionIsNotAnEncryptedFile(t *testing.T) {
	raw, err := encryptEntries(map[string]string{"seed": "value"}, "passphrase", kdfParams{memoryKiB: minKDFMemoryKiB, time: 1, threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	raw[len(encryptedMagic)] = encryptedVersion + 1
	if _, err := decryptEntries(raw, "passphrase"); !errors.Is(err, ErrBadEncryptedFile) {
		t.Errorf("decryptEntries = %v, want ErrBadEncryptedFile", err)
	}
}

func TestAChangedBodyDoesNotOpenTheFile(t *testing.T) {
	raw, err := encryptEntries(map[string]string{"seed": "value"}, "passphrase", kdfParams{memoryKiB: minKDFMemoryKiB, time: 1, threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0x01
	if _, err := decryptEntries(raw, "passphrase"); !errors.Is(err, ErrWrongPassphrase) {
		t.Errorf("decryptEntries = %v, want ErrWrongPassphrase", err)
	}
}

func TestTheEncryptedHeaderHasTheDefaultCost(t *testing.T) {
	raw, err := encryptEntries(map[string]string{}, "passphrase", getDefaultKDFParams())
	if err != nil {
		t.Fatal(err)
	}
	params, _, err := readHeader(raw[:headerSize])
	if err != nil || params.memoryKiB < 64*1024 || params.time != 3 || params.threads != 1 {
		t.Errorf("header params = %+v, %v, want at least 64 MiB, t=3, p=1", params, err)
	}
}

func TestAHeaderAskingForMoreThanTheCapIsNotOpened(t *testing.T) {
	salt := make([]byte, saltSize)
	for name, params := range map[string]kdfParams{
		"a gibibyte of memory":      {memoryKiB: 1 << 20, time: 3, threads: 1},
		"more memory than the cap":  {memoryKiB: maxKDFMemoryKiB + 1, time: 3, threads: 1},
		"more passes than the cap":  {memoryKiB: 64 * 1024, time: maxKDFTime + 1, threads: 1},
		"more threads than the cap": {memoryKiB: 64 * 1024, time: 3, threads: maxKDFThreads + 1},
	} {
		t.Run(name, func(t *testing.T) {
			raw := append(writeHeader(params, salt), make([]byte, 64)...)
			if _, err := decryptEntries(raw, "passphrase"); !errors.Is(err, ErrBadEncryptedFile) {
				t.Errorf("decryptEntries = %v, want a refusal before any key derivation", err)
			}
		})
	}
}

func TestAHeaderWithTheDefaultCostIsRead(t *testing.T) {
	header := writeHeader(getDefaultKDFParams(), make([]byte, saltSize))
	params, _, err := readHeader(header)
	if err != nil || params != getDefaultKDFParams() {
		t.Errorf("readHeader = %+v, %v, want the default cost", params, err)
	}
}

func TestAPlaintextFileWritesOneWarningToTheLog(t *testing.T) {
	var warnings []string
	store := newFastTestStore(t.TempDir())
	store.UsePlaintext()
	store.warn = func(text string) { warnings = append(warnings, text) }

	for _, name := range []string{"first", "second"} {
		if err := store.Write(t.Context(), name, "value"); err != nil {
			t.Fatal(err)
		}
	}

	if len(warnings) != 1 || warnings[0] != domainkeyfile.WarningPlaintext {
		t.Errorf("warnings = %q, want one plaintext warning", warnings)
	}
}
