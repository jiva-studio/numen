package file_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
)

func TestAStatCarriesTheHashOfTheContentAndTheVersionOfTheVault(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"samples/A.md": "body"})
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	u := file.NewHashFile(vaultreader.Readers{}, writers)
	before, err := u.Execute(t.Context(), v, "samples/A.md")
	if err != nil {
		t.Fatal(err)
	}
	writer, err := writers.OpenNoteWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(t.Context(), "samples/A.md", []byte("longer body"), domain.FileStat{Hash: before.Hash}); err != nil {
		t.Fatal(err)
	}

	after, err := u.Execute(t.Context(), v, "samples/A.md")

	if err != nil {
		t.Fatal(err)
	}
	if before.Hash != domain.HashContent([]byte("body")) || before.Size != 4 || before.Path != "samples/A.md" {
		t.Errorf("the stat was %+v", before)
	}
	if after.Hash != domain.HashContent([]byte("longer body")) || after.Version != before.Version+1 {
		t.Errorf("the stat after a write was %+v after %+v", after, before)
	}
}

func TestAStatOfAFileThatIsNotThereReturnsNotExist(t *testing.T) {
	v := vaulttest.NewVault(t, nil)

	_, err := file.NewHashFile(vaultreader.Readers{}, vaultwriter.VaultWriters{}).Execute(t.Context(), v, "gone.md")

	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a stat of a file that is not there returned %v", err)
	}
}

func TestFullHashRefreshesRangedReadsAfterARewriteWithTheSameSizeAndTime(t *testing.T) {
	const path = "report.pdf"
	v := vaulttest.NewVault(t, map[string]string{path: "old"})
	u := file.NewHashFile(vaultreader.Readers{}, vaultwriter.VaultWriters{})
	before, err := u.ExecuteKnown(t.Context(), v, path)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(v.Path, path)
	if err := os.WriteFile(name, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(name, before.ModTime, before.ModTime); err != nil {
		t.Fatal(err)
	}
	current, err := u.Execute(t.Context(), v, path)
	if err != nil {
		t.Fatal(err)
	}
	ranged, err := u.ExecuteKnown(t.Context(), v, path)
	if err != nil || ranged.Hash != current.Hash || ranged.Hash == before.Hash {
		t.Fatalf("cached = %s, actual = %s, old = %s, err = %v", ranged.Hash, current.Hash, before.Hash, err)
	}
}
