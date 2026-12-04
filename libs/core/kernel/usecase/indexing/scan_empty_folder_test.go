package indexing_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
)

// unmount moves the vault folder aside and leaves an empty folder at its path, as an unmounted
// drive leaves its mount point. It returns where the vault folder went.
func (s *versionScene) unmount(t *testing.T) string {
	t.Helper()
	drive := filepath.Join(testsupport.CreateTempDir(t), "drive")
	if err := os.Rename(s.v.Path, drive); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.v.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	return drive
}

func (s *versionScene) mount(t *testing.T, drive string) {
	t.Helper()
	if err := os.Remove(s.v.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(drive, s.v.Path); err != nil {
		t.Fatal(err)
	}
}

func (s *versionScene) requireNoteCount(t *testing.T, want int) {
	t.Helper()
	summary, err := s.db.NoteQueries().GetSummary(t.Context(), s.v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Notes != want {
		t.Errorf("the index holds %d notes of %s, want %d", summary.Notes, s.v.Name, want)
	}
}

func TestScanKeepsTheIndexOfAVaultWhoseFolderIsEmpty(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Links/Talk.md": talkNote, "Links/Lecture.md": lectureNote})
	s.scan(t)
	transcript := s.putVersion(t, "Links/Talk.md", importerPlugin, "transcript")
	lecture := s.putVersion(t, "Links/Lecture.md", importerPlugin, "lecture")
	drive := s.unmount(t)

	scan := indexing.NewScanWithVersions(scanner(vaultreader.Readers{}, s.db), s.orphans)
	res, err := scan.Execute(t.Context(), s.v)

	if !errors.Is(err, indexing.ErrVaultUnavailable) {
		t.Errorf("a scan of the empty folder in place of the vault returned no error, want the vault reported as unavailable")
	}
	if res.Removed != 0 {
		t.Errorf("a scan of the empty folder in place of the vault removed %d notes from the index, want 0", res.Removed)
	}
	s.requireNoteCount(t, 2)
	s.requirePresent(t, transcript)
	s.requirePresent(t, lecture)

	s.mount(t, drive)
	if res := runScan(t, scan, s.v); res.Removed != 0 || res.Indexed != 0 {
		t.Errorf("the scan after the drive came back indexed %d and removed %d notes, want both 0", res.Indexed, res.Removed)
	}
	s.requireNoteCount(t, 2)
	s.requirePresent(t, transcript)
	s.requirePresent(t, lecture)
}

func TestScanEmptiesTheIndexOfAVaultWhoseNotesWereAllDeleted(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Links/Talk.md": talkNote, "Links/Lecture.md": lectureNote})
	s.scan(t)
	transcript := s.putVersion(t, "Links/Talk.md", importerPlugin, "transcript")
	lecture := s.putVersion(t, "Links/Lecture.md", importerPlugin, "lecture")

	s.remove(t, "Links/Talk.md")
	s.remove(t, "Links/Lecture.md")
	s.scan(t)

	s.requireNoteCount(t, 0)
	s.requireGone(t, "Links/Talk.md", transcript)
	s.requireGone(t, "Links/Lecture.md", lecture)
}
