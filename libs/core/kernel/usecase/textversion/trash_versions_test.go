package textversion_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
)

const (
	trashedScanPath = ".trash/" + scanPath
	pressPath       = "books/press.pdf"
)

func (s *scene) trashScan(t *testing.T) {
	t.Helper()
	s.requestText(t)
	s.runEntry(t, ocr)
	delete(s.files, scanPath)
	if err := s.stores.Index.Vaults().TextVersions().MoveVersions(t.Context(), s.vault.ID, scanPath, trashedScanPath); err != nil {
		t.Fatal(err)
	}
}

func (s *scene) putPress(t *testing.T) domain.TextVersion {
	t.Helper()
	s.files[pressPath] = []byte("%PDF press, a proof")
	if err := s.reader.create(t.Context(), pressPath, ""); err != nil {
		t.Fatal(err)
	}
	records := s.stores.ListRecords(t, pressPath)
	if len(records) != 1 {
		t.Fatalf("%s has the versions %+v, want one", pressPath, records)
	}
	return records[0].Version
}

func (s *scene) newTrash(reported *[]domain.VaultID) textversion.TrashVersions {
	report := func(id domain.VaultID) {
		if reported != nil {
			*reported = append(*reported, id)
		}
	}
	return textversion.NewTrashVersions(s.versions.Texts, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, report)
}

func (s *scene) deleteUnder(t *testing.T, path string, kept ...string) {
	t.Helper()
	if err := s.newTrash(nil).DeleteUnder(t.Context(), s.vault, path, kept); err != nil {
		t.Fatal(err)
	}
}

func (s *scene) requireTexts(t *testing.T, want int) {
	t.Helper()
	if records, files := s.stores.ListRecords(t, ""), s.stores.ListFiles(t); len(records) != want || len(files) != want {
		t.Errorf("the vault has %d records and %d files of texts, want %d of each", len(records), len(files), want)
	}
}

func TestDeleteTrashedRemovesRecordsAndFilesOfTrashedVersions(t *testing.T) {
	s := newScene(t)
	s.trashScan(t)
	var reported []domain.VaultID

	if err := s.newTrash(&reported).DeleteUnder(t.Context(), s.vault, ".trash", nil); err != nil {
		t.Fatal(err)
	}

	s.requireTexts(t, 0)
	if !slices.Equal(reported, []domain.VaultID{s.vault.ID}) {
		t.Errorf("reported %v, want the vault once", reported)
	}
}

func TestDeleteTrashedKeepsVersionsOfOtherFiles(t *testing.T) {
	s := newScene(t)
	s.trashScan(t)

	s.deleteUnder(t, ".trash", ".trash/books")

	s.requireTexts(t, 2)
}

func TestDeletingAtTheRootDeletesTheVersionsOfEveryMissingPathNotRetained(t *testing.T) {
	s := newScene(t)
	s.trashScan(t)
	press := s.putPress(t)
	delete(s.files, pressPath)

	s.deleteUnder(t, "", ".trash")

	s.requireTexts(t, 2)
	if s.hasFile(t, press.File) {
		t.Errorf("the text of %s is still there", pressPath)
	}
}

// Whoever found a path gone may have looked before a move filed versions at it, so the versions of a path
// the vault holds a file at are kept.
func TestDeletingRetainsTheVersionsOfAnExistingFile(t *testing.T) {
	s := newScene(t)
	s.requestText(t)
	s.runEntry(t, ocr)

	s.deleteUnder(t, scanPath)

	s.requireTexts(t, 2)
}

func TestDeletingKeepsTheTextOfACopyTheVaultStillHas(t *testing.T) {
	s := newScene(t)
	size := int64(len(s.files[scanPath]))
	s.trashScan(t)
	s.stores.SaveSource(t, domain.Source{FileStat: domain.FileStat{Path: "books/copy.pdf", Size: size, ModTime: getFilesTime()}})

	s.deleteUnder(t, ".trash")

	s.requireTexts(t, 2)
	if got := s.stores.ListRecords(t, "books/copy.pdf"); len(got) != 2 {
		t.Errorf("the copy has the versions %+v, want the two of the scan", got)
	}
}

func TestDeletingKeepsTheTextOfACopyTheVaultOnlyLists(t *testing.T) {
	s := newScene(t)
	listed := vault.AbsentFile{
		Path: "books/copy.pdf", Size: int64(len(s.files[scanPath])), Hash: s.getContentHash(), Mtime: getFilesTime(), Provider: "org.example.sync",
	}
	s.trashScan(t)
	if err := s.stores.Index.Vaults().AbsentFiles().PutAbsentFiles(t.Context(), s.vault, []vault.AbsentFile{listed}); err != nil {
		t.Fatal(err)
	}

	s.deleteUnder(t, ".trash")

	s.requireTexts(t, 2)
}

func TestDeletingKeepsATextThatWaitsForItsFile(t *testing.T) {
	s := newScene(t)
	files, err := s.stores.Files.Open(s.vault)
	if err != nil {
		t.Fatal(err)
	}
	waiting := textdomain.Record{
		Version: domain.TextVersion{PluginID: pdfReader, Key: "k", Kind: kindPage, InputHash: "ab12", CreateTime: getFilesTime()},
		Root:    textdomain.Root{Size: 7, Hash: "ab12"}, WriteTime: getFilesTime().Add(time.Hour),
	}
	if _, err := files.WriteTextFile(t.Context(), waiting, []domain.TextSegment{{Text: "of a book on its way"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := textversion.NewReadFiles(s.versions.Texts, s.versions.Changes).Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}

	s.deleteUnder(t, "")

	s.requireTexts(t, 1)
}
