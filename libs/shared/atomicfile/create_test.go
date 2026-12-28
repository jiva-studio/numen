package atomicfile_test

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

func readNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

type readerFunc func([]byte) (int, error)

func (read readerFunc) Read(buffer []byte) (int, error) { return read(buffer) }

func TestCreateShowsTheFileOnlyWithItsWholeContent(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Ganges.md")
	checkAbsent := readerFunc(func([]byte) (int, error) {
		if _, err := os.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the file exists while its content is written: %v", err)
		}
		return 0, io.EOF
	})
	content := io.MultiReader(strings.NewReader("half "), checkAbsent, strings.NewReader("and half"))

	if err := atomicfile.Create(t.Context(), openRoot(t, dir), "Ganges.md", content, 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "half and half" {
		t.Errorf("the file has %q", got)
	}
	if names := readNames(t, dir); len(names) != 1 {
		t.Errorf("the folder has %v, want only the file", names)
	}
}

func TestCreateRemovesTheTemporaryFileWhenTheSourceFails(t *testing.T) {
	dir := t.TempDir()
	broken := errors.New("the disk went away")
	source := io.MultiReader(strings.NewReader("half"), iotest.ErrReader(broken))

	if err := atomicfile.Create(t.Context(), openRoot(t, dir), "Ganges.md", source, 0o644); !errors.Is(err, broken) {
		t.Errorf("error = %v, want %v", err, broken)
	}

	if names := readNames(t, dir); len(names) != 0 {
		t.Errorf("the failed creation left %v", names)
	}
}

func TestConcurrentCreatesOfOneNameHaveOneWinner(t *testing.T) {
	const racers = 8
	dir := t.TempDir()
	root := openRoot(t, dir)
	errs := make([]error, racers)
	var ready, done sync.WaitGroup
	ready.Add(racers)
	begin := make(chan struct{})
	for i := range racers {
		done.Go(func() {
			// The content is read after the check of the name, so every racer reaches the publishing call.
			content := io.MultiReader(readerFunc(func([]byte) (int, error) {
				ready.Done()
				<-begin
				return 0, io.EOF
			}), strings.NewReader(strings.Repeat("x", i+1)))
			errs[i] = atomicfile.Create(t.Context(), root, "Ganges.md", content, 0o644)
		})
	}
	ready.Wait()
	close(begin)
	done.Wait()

	winner := -1
	for i, err := range errs {
		switch {
		case err == nil && winner >= 0:
			t.Errorf("racers %d and %d both created the file", winner, i)
		case err == nil:
			winner = i
		case !errors.Is(err, fs.ErrExist):
			t.Errorf("racer %d: %v, want fs.ErrExist", i, err)
		}
	}
	if winner < 0 {
		t.Fatal("no racer created the file")
	}
	got, err := os.ReadFile(filepath.Join(dir, "Ganges.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != winner+1 {
		t.Errorf("the file has %d bytes, want the %d of the winner", len(got), winner+1)
	}
	if names := readNames(t, dir); len(names) != 1 {
		t.Errorf("the folder has %v, want only the file", names)
	}
}
