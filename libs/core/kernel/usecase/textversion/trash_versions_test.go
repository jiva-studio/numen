package textversion_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
)

const trashedScanPath = ".trash/" + scanPath

func (s *scene) trashScan(t *testing.T) domain.TextVersion {
	t.Helper()
	s.requestText(t)
	s.runEntry(t, ocr)
	version, ok := s.findVersion(t, s.getReaderVersion())
	if !ok {
		t.Fatal("the scan has no version")
	}
	version.Path = trashedScanPath
	writer, err := s.repo.OpenVersionWriter(s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.SaveVersion(t.Context(), version); err != nil {
		t.Fatal(err)
	}
	return version
}

func (s *scene) getTrashedVersions(t *testing.T) []domain.TextVersion {
	t.Helper()
	reader, err := s.repo.OpenVersionReader(s.vault)
	if err != nil {
		t.Fatal(err)
	}
	found, err := reader.GetVersionsUnder(t.Context(), ".trash")
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestDeleteTrashedRemovesRecordsAndFilesOfTrashedVersions(t *testing.T) {
	s := newScene(t)
	version := s.trashScan(t)
	trash := textversion.NewTrashVersions(s.repo, s.folders, fileReaders(s.files), vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()})

	if err := trash.DeleteUnder(t.Context(), s.vault, ".trash", nil); err != nil {
		t.Fatal(err)
	}

	if got := s.getTrashedVersions(t); len(got) != 0 {
		t.Errorf("the trash still has versions: %v", got)
	}
	if s.folders.has(version.PluginID + "/" + version.File) {
		t.Errorf("the file %s of the trashed version is still in the folder of %s", version.File, version.PluginID)
	}
}

func TestDeleteTrashedKeepsVersionsOfOtherFiles(t *testing.T) {
	s := newScene(t)
	s.trashScan(t)
	trash := textversion.NewTrashVersions(s.repo, s.folders, fileReaders(s.files), vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()})

	if err := trash.DeleteUnder(t.Context(), s.vault, ".trash", []string{".trash/books"}); err != nil {
		t.Fatal(err)
	}

	if got := s.getTrashedVersions(t); len(got) != 1 {
		t.Errorf("the versions of a file that stays were deleted: %v", got)
	}
}

func TestDeletingAtTheRootDeletesTheVersionsOfEveryMissingPathNotRetained(t *testing.T) {
	s := newScene(t)
	trashed := s.trashScan(t)
	version, ok := s.findVersion(t, s.getReaderVersion())
	if !ok {
		t.Fatal("the scan has no version")
	}
	delete(s.files, scanPath)
	trash := textversion.NewTrashVersions(s.repo, s.folders, fileReaders(s.files), vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()})

	if err := trash.DeleteUnder(t.Context(), s.vault, "", []string{".trash"}); err != nil {
		t.Fatal(err)
	}

	reader, err := s.repo.OpenVersionReader(s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if left, err := reader.GetVersions(t.Context(), scanPath); err != nil || len(left) != 0 {
		t.Errorf("the scan keeps the versions %v (%v), want none of %s", left, err, version.GetID())
	}
	if got := s.getTrashedVersions(t); len(got) != 1 || got[0].GetID() != trashed.GetID() {
		t.Errorf("the trash holds the versions %v, want the trashed scan", got)
	}
}

// Whoever found a path gone may have looked before a move filed versions at it, so the versions of a path
// the vault holds a file at are kept.
func TestDeletingRetainsTheVersionsOfAnExistingFile(t *testing.T) {
	s := newScene(t)
	s.requestText(t)
	s.runEntry(t, ocr)
	version, ok := s.findVersion(t, s.getReaderVersion())
	if !ok {
		t.Fatal("the scan has no version")
	}
	trash := textversion.NewTrashVersions(s.repo, s.folders, fileReaders(s.files), vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()})

	if err := trash.DeleteUnder(t.Context(), s.vault, scanPath, nil); err != nil {
		t.Fatal(err)
	}

	if _, ok := s.findVersion(t, version.GetID()); !ok {
		t.Errorf("the scan at %s lost the version %s", scanPath, version.GetID())
	}
}
