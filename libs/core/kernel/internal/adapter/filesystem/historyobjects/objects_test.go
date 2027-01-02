package historyobjects_test

import (
	"bytes"
	"compress/gzip"
	"context"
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

func TestContentListingMatchesDiskAndIgnoresTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	objects := historyobjects.New(dir, testsupport.NewClock())
	ctx := t.Context()
	if list, err := objects.ListContents(ctx); err != nil || len(list) != 0 {
		t.Fatalf("missing folder: %v, %v", list, err)
	}
	hash, err := objects.PutContent(ctx, []byte(heat))
	if err != nil {
		t.Fatal(err)
	}
	path := getObjectPath(dir, hash)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), ".tmp-1"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	list, err := objects.ListContents(ctx)
	if err != nil || len(list) != 1 || list[0].Hash != hash || list[0].Size != info.Size() || !list[0].Time.Equal(info.ModTime()) {
		t.Errorf("list = %v, error = %v, want only %s", list, err, hash)
	}
	if size, err := objects.GetContentSize(ctx, hash); err != nil || size != info.Size() {
		t.Errorf("size = %d, error = %v, want %d", size, err, info.Size())
	}
	for range 2 {
		if err := objects.RemoveContent(ctx, hash); err != nil {
			t.Fatal(err)
		}
	}
	if size, err := objects.GetContentSize(ctx, hash); err != nil || size != 0 {
		t.Errorf("removed content: size = %d, error = %v", size, err)
	}
}

func TestContentOperationsRespectCancellation(t *testing.T) {
	objects := historyobjects.New(t.TempDir(), testsupport.NewClock())
	hash, err := objects.PutContent(t.Context(), []byte(heat))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, putErr := objects.PutContent(ctx, []byte("new"))
	_, readErr := objects.ReadContent(ctx, hash)
	_, listErr := objects.ListContents(ctx)
	_, sizeErr := objects.GetContentSize(ctx, hash)
	removeErr := objects.RemoveContent(ctx, hash)
	lockErr := objects.RunLocked(ctx, func() error {
		t.Error("ran under a canceled context")
		return nil
	})
	for name, err := range map[string]error{
		"put": putErr, "read": readErr, "list": listErr, "size": sizeErr, "remove": removeErr, "lock": lockErr,
	} {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s: error = %v, want cancellation", name, err)
		}
	}
	if got, err := objects.ReadContent(t.Context(), hash); err != nil || string(got) != heat {
		t.Errorf("content after cancellation = %q, error = %v", got, err)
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

func TestShortContentNamesDoNotSelectAnObjectFolder(t *testing.T) {
	dir := t.TempDir()
	objects := historyobjects.New(dir, testsupport.NewClock())
	ctx := t.Context()
	folder := filepath.Join(dir, "objects", "ab")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "a", "ab", "abc"} {
		if _, err := objects.ReadContent(ctx, name); !errors.Is(err, historydomain.ErrContentNotKept) {
			t.Errorf("read %q: %v, want missing content", name, err)
		}
		if size, err := objects.GetContentSize(ctx, name); err != nil || size != 0 {
			t.Errorf("size %q: %d, %v, want zero", name, size, err)
		}
		if err := objects.RemoveContent(ctx, name); err != nil {
			t.Errorf("remove %q: %v", name, err)
		}
	}
	if _, err := os.Stat(folder); err != nil {
		t.Errorf("object folder after removals: %v", err)
	}
}

func TestContentOperationsPropagateFilesystemErrors(t *testing.T) {
	dir := t.TempDir()
	objects := historyobjects.New(dir, testsupport.NewClock())
	ctx := t.Context()
	hash := domain.HashContent([]byte(heat))
	path := getObjectPath(dir, hash)
	if err := os.MkdirAll(filepath.Join(path, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := objects.ReadContent(ctx, hash); err == nil || errors.Is(err, historydomain.ErrContentNotKept) {
		t.Errorf("read a directory: %v, want a filesystem error", err)
	}
	if err := objects.RemoveContent(ctx, hash); err == nil {
		t.Error("removed a nonempty directory")
	}
	blocked := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocked, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	objects = historyobjects.New(blocked, testsupport.NewClock())
	_, putErr := objects.PutContent(ctx, []byte(heat))
	_, listErr := objects.ListContents(ctx)
	_, sizeErr := objects.GetContentSize(ctx, hash)
	lockErr := objects.RunLocked(ctx, func() error { return nil })
	for name, err := range map[string]error{"put": putErr, "list": listErr, "size": sizeErr, "lock": lockErr} {
		if err == nil {
			t.Errorf("%s: expected a failure with a regular file at the history folder", name)
		}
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
