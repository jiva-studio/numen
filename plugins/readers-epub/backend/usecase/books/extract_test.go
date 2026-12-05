package books

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/internal/testsupport"
)

// writtenBook is a book on disk: the vault it is in, its name and the size and the modification time of its file.
type writtenBook struct {
	files *hosttest.Vault
	name  string
	size  int64
	mtime int64
}

func writeBook(t *testing.T) writtenBook {
	t.Helper()
	name := "pictured.epub"
	files := hosttest.CreateOnDisk(t, "vault", map[string]string{name: string(testsupport.CreateImageEpub(t))})
	info, err := files.StatFile(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	return writtenBook{files: files, name: name, size: info.Size, mtime: info.ModTime.UnixNano()}
}

func readEntry(t *testing.T, files *hosttest.Vault, path, entry string, baseline *Baseline) ([]byte, error) {
	t.Helper()
	books := NewReader(func(id domain.VaultID) host.FileReader { return files.With(id) })
	t.Cleanup(books.Close)
	return books.ReadBookEntry(t.Context(),
		path, entry, baseline)
}

func TestReadBookEntryAnswersTheBytesOfTheEntry(t *testing.T) {
	book := writeBook(t)
	files, name, size, mtime := book.files, book.name, book.size, book.mtime
	body, err := readEntry(t, files, name, "EPUB/cover.png", &Baseline{Size: size, Mtime: mtime})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, testsupport.GetPNGBytes()) {
		t.Errorf("the entry is %q, want the picture's bytes", body)
	}
}

func TestReadBookEntryAnswersWithoutABaseline(t *testing.T) {
	book := writeBook(t)
	files, name := book.files, book.name
	if _, err := readEntry(t, files, name, "EPUB/cover.png", nil); err != nil {
		t.Fatal(err)
	}
}

func TestReadBookEntry_ErrorsOnChangedFile(t *testing.T) {
	book := writeBook(t)
	files, name, size, mtime := book.files, book.name, book.size, book.mtime
	cases := map[string]*Baseline{
		"another size":  {Size: size + 1, Mtime: mtime},
		"another stamp": {Size: size, Mtime: mtime + 1},
	}
	for label, baseline := range cases {
		t.Run(label, func(t *testing.T) {
			_, err := readEntry(t, files, name, "EPUB/cover.png", baseline)
			if codeOf(err) != KindFailedPrecondition {
				t.Fatalf("code = %v (%v), want failed precondition", codeOf(err), err)
			}
		})
	}
}

func TestReadBookEntry_ErrorsOnMissingArchiveEntry(t *testing.T) {
	book := writeBook(t)
	files, name := book.files, book.name
	_, err := readEntry(t, files, name, "EPUB/missing.png", nil)
	if codeOf(err) != KindNotFound {
		t.Fatalf("code = %v (%v), want not found", codeOf(err), err)
	}
}

func TestReadBookEntry_ErrorsOnPathOutsideVault(t *testing.T) {
	files := writeBook(t).files
	outside := filepath.Join(t.TempDir(), "outside.epub")
	if err := os.WriteFile(outside, testsupport.CreateImageEpub(t), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := readEntry(t, files, outside, "EPUB/cover.png", nil)
	if codeOf(err) != KindPermissionDenied {
		t.Fatalf("code = %v (%v), want permission denied", codeOf(err), err)
	}
	if !strings.Contains(err.Error(), "path outside allowed vault root") {
		t.Fatalf("err = %v, want the outside-vault message", err)
	}
}

func TestReadBookEntry_ErrorsOnInvalidBook(t *testing.T) {
	files := writeBook(t).files
	files.WriteFile("junk.epub", "junk")
	_, err := readEntry(t, files, "junk.epub", "EPUB/cover.png", nil)
	if codeOf(err) != KindInvalidArgument {
		t.Fatalf("code = %v (%v), want invalid argument", codeOf(err), err)
	}
}

func TestReadBookEntry_ErrorsOnEmptyPath(t *testing.T) {
	files := writeBook(t).files
	_, err := readEntry(t, files, "", "EPUB/cover.png", nil)
	if codeOf(err) != KindInvalidArgument {
		t.Fatalf("code = %v (%v), want invalid argument", codeOf(err), err)
	}
}

func TestReadBookEntry_ErrorsOnEmptyEntry(t *testing.T) {
	book := writeBook(t)
	files, name := book.files, book.name
	_, err := readEntry(t, files, name, "", nil)
	if codeOf(err) != KindInvalidArgument {
		t.Fatalf("code = %v (%v), want invalid argument", codeOf(err), err)
	}
}

func TestReadBookEntry_ErrorsOnMissingBook(t *testing.T) {
	files := writeBook(t).files
	subDir := filepath.Join(files.Vault().Path, "sub")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"nonexistent.epub", "sub"} {
		t.Run(target, func(t *testing.T) {
			_, err := readEntry(t, files, target, "EPUB/cover.png", nil)
			if codeOf(err) != KindNotFound {
				t.Fatalf("code = %v (%v), want not found", codeOf(err), err)
			}
		})
	}
}

func TestReadBookEntryAnswersWithZeroMtimeBaseline(t *testing.T) {
	book := writeBook(t)
	files, name, size := book.files, book.name, book.size
	if _, err := readEntry(t, files, name, "EPUB/cover.png", &Baseline{Size: size, Mtime: 0}); err != nil {
		t.Fatalf("expected success with Mtime == 0, got %v", err)
	}
}
