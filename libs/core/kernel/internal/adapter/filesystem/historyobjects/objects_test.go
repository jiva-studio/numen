package historyobjects_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const heat = "# Heat\nHeat flows from the warmer body to the colder one.\n"

func getObjectPath(dir, hash string) string {
	return filepath.Join(dir, "objects", hash[:2], hash[2:])
}

func countObjects(t *testing.T, dir string) int {
	t.Helper()
	count := 0
	err := filepath.WalkDir(filepath.Join(dir, "objects"), func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			count++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func TestContentIsStoredGzippedByItsHash(t *testing.T) {
	dir := t.TempDir()
	objects := historyobjects.New(dir, testsupport.NewClock())

	hash, err := objects.PutContent(t.Context(), []byte(heat))
	if err != nil {
		t.Fatal(err)
	}

	if hash != domain.HashContent([]byte(heat)) {
		t.Fatalf("the content was kept under %q, want the SHA-256 of its bytes", hash)
	}
	file, err := os.Open(getObjectPath(dir, hash))
	if err != nil {
		t.Fatalf("no content file under objects/<2 hex>/<rest>: %v", err)
	}
	testsupport.CloseAfter(t, file)
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		t.Fatalf("the content file is not gzip: %v", err)
	}
	raw, err := io.ReadAll(unzipped)
	if err != nil || string(raw) != heat {
		t.Errorf("the content file holds %q (%v)", raw, err)
	}
}

func TestStoredContentReadsBack(t *testing.T) {
	objects := historyobjects.New(t.TempDir(), testsupport.NewClock())
	hash, err := objects.PutContent(t.Context(), []byte(heat))
	if err != nil {
		t.Fatal(err)
	}

	raw, err := objects.ReadContent(t.Context(), hash)

	if err != nil || string(raw) != heat {
		t.Errorf("read %q (%v), want the content that was kept", raw, err)
	}
}

func TestEqualContentIsStoredOnce(t *testing.T) {
	dir := t.TempDir()
	objects := historyobjects.New(dir, testsupport.NewClock())

	for range 3 {
		if _, err := objects.PutContent(t.Context(), []byte(heat)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := objects.PutContent(t.Context(), []byte("# Cold\n")); err != nil {
		t.Fatal(err)
	}

	if got := countObjects(t, dir); got != 2 {
		t.Errorf("%d content files for two contents", got)
	}
}

func TestMissingContentReadsAsNotStored(t *testing.T) {
	objects := historyobjects.New(t.TempDir(), testsupport.NewClock())

	_, err := objects.ReadContent(t.Context(), domain.HashContent([]byte(heat)))

	if !errors.Is(err, historydomain.ErrContentNotKept) {
		t.Errorf("reading content that was never kept returned %v", err)
	}
}

func TestTornContentReadsAsNotStored(t *testing.T) {
	dir := t.TempDir()
	objects := historyobjects.New(dir, testsupport.NewClock())
	hash, err := objects.PutContent(t.Context(), []byte(heat))
	if err != nil {
		t.Fatal(err)
	}
	path := getObjectPath(dir, hash)
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, whole[:len(whole)/2], 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = objects.ReadContent(t.Context(), hash)

	if !errors.Is(err, historydomain.ErrContentNotKept) {
		t.Errorf("reading a torn content file returned %v", err)
	}
}

func TestContentThatDoesNotMatchItsHashReadsAsNotStored(t *testing.T) {
	dir := t.TempDir()
	objects := historyobjects.New(dir, testsupport.NewClock())
	hash, err := objects.PutContent(t.Context(), []byte(heat))
	if err != nil {
		t.Fatal(err)
	}
	var other bytes.Buffer
	zipped := gzip.NewWriter(&other)
	if _, err := zipped.Write([]byte("# Cold\nSomething else entirely.\n")); err != nil {
		t.Fatal(err)
	}
	if err := zipped.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(getObjectPath(dir, hash), other.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = objects.ReadContent(t.Context(), hash)

	if !errors.Is(err, historydomain.ErrContentNotKept) {
		t.Errorf("reading content that does not match its hash returned %v", err)
	}
}
