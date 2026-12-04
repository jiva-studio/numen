package derivedfile

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestOpenDerivedValidationAndBasicOperations(t *testing.T) {
	root := t.TempDir()
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}

	// Rejects empty areas, slash areas, ".", "..", and non-existent vault root.
	if _, err := OpenDerived(root, vaultconfig.Options{}, ""); err == nil {
		t.Error("OpenDerived with only empty area returned nil error")
	}
	for _, bad := range []string{"a/b", `a\b`, ".", ".."} {
		if _, err := OpenDerived(root, vaultconfig.Options{}, bad); err == nil {
			t.Errorf("OpenDerived(%q) returned nil error", bad)
		}
	}
	if _, err := OpenDerived(filepath.Join(root, "does-not-exist"), vaultconfig.Options{}, "area"); err == nil {
		t.Error("OpenDerived on missing root returned nil error")
	}

	// Skips empty area and uses first non-empty as Area().
	store, err := OpenDerived(root, vaultconfig.Options{}, "", "primary", "secondary")
	if err != nil {
		t.Fatalf("OpenDerived: %v", err)
	}
	if store.Area() != "primary" {
		t.Errorf("Area() = %q, want primary", store.Area())
	}

	// WriteStream + Open + Read + List + Rename + Remove + RemoveAll.
	n, err := store.WriteStream(t.Context(), "primary/sub/data.bin", bytes.NewReader([]byte("hello world")))
	if err != nil || n != 11 {
		t.Fatalf("WriteStream = (%d, %v), want (11, nil)", n, err)
	}
	rc, size, err := store.Open(t.Context(), "primary/sub/data.bin")
	if err != nil || size != 11 {
		t.Fatalf("Open = (%d, %v), want (11, nil)", size, err)
	}
	gotBytes, err := io.ReadAll(rc)
	if closeErr := rc.Close(); closeErr != nil {
		t.Fatalf("rc.Close: %v", closeErr)
	}
	if err != nil || string(gotBytes) != "hello world" {
		t.Fatalf("Open read = (%q, %v)", string(gotBytes), err)
	}

	// Append adds bytes to existing file.
	if err := store.Append(t.Context(), "primary/sub/data.bin", []byte("!")); err != nil {
		t.Fatalf("Append: %v", err)
	}
	readBack, err := store.Read(t.Context(), "primary/sub/data.bin")
	if err != nil || string(readBack) != "hello world!" {
		t.Fatalf("Read after Append = (%q, %v)", string(readBack), err)
	}

	// List returns sorted files and omits subdirectories, and returns nil on missing dir.
	if err := store.Write(t.Context(), "primary/sub/a.bin", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := store.Write(t.Context(), "primary/sub/nested/c.bin", []byte("c")); err != nil {
		t.Fatal(err)
	}
	listed, err := store.List(t.Context(), "primary/sub")
	if err != nil || len(listed) != 2 || listed[0].Name != "primary/sub/a.bin" || listed[1].Name != "primary/sub/data.bin" {
		t.Errorf("List(primary/sub) = (%+v, %v)", listed, err)
	}
	if empty, err := store.List(t.Context(), "primary/missing"); err != nil || empty != nil {
		t.Errorf("List(missing) = (%+v, %v), want (nil, nil)", empty, err)
	}

	// Rename moves file to secondary area.
	if err := store.Write(t.Context(), "secondary/placeholder", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := store.Rename(t.Context(), "primary/sub/a.bin", "secondary/moved.bin"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	moved, err := store.Read(t.Context(), "secondary/moved.bin")
	if err != nil || string(moved) != "a" {
		t.Errorf("Read moved = (%q, %v)", string(moved), err)
	}

	// Outside area rejected with vault.ErrOutside.
	if _, err := store.Read(t.Context(), "other/file.txt"); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("Read outside area = %v, want ErrOutside", err)
	}

	// IndexClaim acquires and releases lock; Remove cleans both file and .claim.
	claim := store.NewIndexClaim("secondary/moved.bin")
	release, err := claim.ClaimIndex(t.Context())
	if err != nil {
		t.Fatalf("ClaimIndex: %v", err)
	}
	if err := release(); err != nil {
		t.Fatalf("release claim: %v", err)
	}
	if err := store.Remove(t.Context(), "secondary/moved.bin"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	// Removing missing file is a no-op.
	if err := store.Remove(t.Context(), "secondary/never-existed"); err != nil {
		t.Errorf("Remove(missing) = %v", err)
	}
	if err := store.RemoveAll(t.Context(), "primary/sub"); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	if err := store.RemoveAll(t.Context(), "primary/not-there"); err != nil {
		t.Errorf("RemoveAll(missing) = %v", err)
	}

	// newShortAppendError wraps nil as io.ErrShortWrite.
	shortErr := newShortAppendError("x", 2, 5, nil)
	if !errors.Is(shortErr, io.ErrShortWrite) || !strings.Contains(shortErr.Error(), "2 of 5") {
		t.Errorf("newShortAppendError(nil) = %v", shortErr)
	}

	// closeAndTruncate with wrote <= 0 closes without truncating.
	tmp := t.TempDir()
	osRoot, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := osRoot.Close(); closeErr != nil {
			t.Errorf("osRoot.Close: %v", closeErr)
		}
	})
	f, err := osRoot.OpenFile("t.bin", os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("keep")); err != nil {
		t.Fatal(err)
	}
	if err := closeAndTruncate(osRoot, f, "t.bin", 0); err != nil {
		t.Errorf("closeAndTruncate(0) = %v", err)
	}
	raw, err := osRoot.ReadFile("t.bin")
	if err != nil || string(raw) != "keep" {
		t.Errorf("after closeAndTruncate(0): (%q, %v)", string(raw), err)
	}
}
