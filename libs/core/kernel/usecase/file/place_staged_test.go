package file_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

type placeFixture struct {
	vault   domain.Vault
	stat    *file.HashFile
	staged  *file.PlaceStagedFile
	indexed []string
}

func openPlaceFixture(t *testing.T, files map[string]string) *placeFixture {
	t.Helper()
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	f := &placeFixture{vault: vaulttest.NewVault(t, files), stat: file.NewHashFile(vaultreader.Readers{}, writers)}
	f.staged = file.NewPlaceStaged(f.stat, file.NewScanFiles(func(_ context.Context, _ domain.Vault, paths []string) error {
		f.indexed = append(f.indexed, paths...)
		return nil
	}), writers)
	return f
}

func (f *placeFixture) place(t *testing.T, path, content string, baseline *domain.FileStat) (domain.FileStat, error) {
	t.Helper()
	return f.staged.Execute(t.Context(), f.vault, file.PlaceInput{
		Path: path, Staged: strings.NewReader(content), ExpectedHash: domain.HashContent([]byte(content)), Baseline: baseline,
	})
}

func (f *placeFixture) read(t *testing.T, path string) string {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(f.vault.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func TestAPlacedFileIsSavedAtItsPathAndIndexed(t *testing.T) {
	f := openPlaceFixture(t, nil)
	const path, content = "Scans/2026/Delta.pdf", "the whole file"

	stat, err := f.place(t, path, content, nil)

	if err != nil {
		t.Fatal(err)
	}
	if got := f.read(t, path); got != content {
		t.Errorf("the placed file has %q, want %q", got, content)
	}
	if stat.Path != path || stat.Hash != domain.HashContent([]byte(content)) || stat.Size != int64(len(content)) {
		t.Errorf("the stat was %+v", stat)
	}
	if !slices.Equal(f.indexed, []string{path}) {
		t.Errorf("indexed %q, want the placed file", f.indexed)
	}
}

func TestAStagedFileWithAnotherHashIsNotPlaced(t *testing.T) {
	f := openPlaceFixture(t, nil)

	_, err := f.staged.Execute(t.Context(), f.vault, file.PlaceInput{
		Path: "Delta.pdf", Staged: strings.NewReader("damaged"), ExpectedHash: domain.HashContent([]byte("whole")),
	})

	if !errors.Is(err, plugin.ErrHashMismatch) {
		t.Fatalf("the placement was %v, want ErrHashMismatch", err)
	}
	if _, err := os.Stat(filepath.Join(f.vault.Path, "Delta.pdf")); !errors.Is(err, fs.ErrNotExist) || len(f.indexed) != 0 {
		t.Errorf("a refused placement made the file (%v) and indexed %q", err, f.indexed)
	}
}

func TestAFileIsNotPlacedOverAnotherWithoutABaseline(t *testing.T) {
	f := openPlaceFixture(t, map[string]string{"Delta.pdf": "mine"})

	_, err := f.place(t, "Delta.pdf", "theirs", nil)

	if got := f.read(t, "Delta.pdf"); !errors.Is(err, vault.ErrAlreadyExists) || got != "mine" {
		t.Errorf("the placement was %v and the file has %q, want ErrAlreadyExists and mine", err, got)
	}
}

func TestAFileIsPlacedOnlyOverTheFileOfItsBaseline(t *testing.T) {
	f := openPlaceFixture(t, map[string]string{"Delta.pdf": "edited here"})
	stale := domain.FileStat{Path: "Delta.pdf", Hash: domain.HashContent([]byte("old"))}

	if _, err := f.place(t, "Delta.pdf", "new content", &stale); !errors.Is(err, edit.ErrStale) {
		t.Fatalf("the placement over a changed file was %v, want ErrStale", err)
	}
	if got := f.read(t, "Delta.pdf"); got != "edited here" {
		t.Errorf("after a refused placement the file has %q", got)
	}

	current, err := f.stat.Execute(t.Context(), f.vault, "Delta.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.place(t, "Delta.pdf", "new content", &current); err != nil {
		t.Fatal(err)
	}
	if got := f.read(t, "Delta.pdf"); got != "new content" {
		t.Errorf("the replaced file has %q", got)
	}
}

func TestAPlacementOverAMissingFileWithABaselineIsStale(t *testing.T) {
	f := openPlaceFixture(t, nil)
	baseline := domain.FileStat{Path: "Gone.pdf", Hash: "h", Size: 1, ModTime: time.Unix(1, 0)}

	if _, err := f.place(t, "Gone.pdf", "x", &baseline); !errors.Is(err, edit.ErrStale) {
		t.Errorf("the placement was %v, want ErrStale", err)
	}
}

func TestAPlacedFileIsNeverReadInPart(t *testing.T) {
	f := openPlaceFixture(t, nil)
	content := strings.Repeat("0123456789abcdef", 1<<19)
	target := filepath.Join(f.vault.Path, "Delta.pdf")
	var partial atomic.Int64
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-done:
				return
			default:
			}
			if got, err := os.ReadFile(target); err == nil && string(got) != content {
				partial.Add(1)
			}
		}
	}()

	_, err := f.place(t, "Delta.pdf", content, nil)
	close(done)
	<-stopped

	if err != nil {
		t.Fatal(err)
	}
	if got := partial.Load(); got != 0 {
		t.Errorf("a reader saw a file that was not whole %d times while it was placed", got)
	}
	if got, readErr := os.ReadFile(target); readErr != nil || string(got) != content {
		t.Errorf("the placed file holds %d bytes (%v), want the %d bytes of the staged file", len(got), readErr, len(content))
	}
}
