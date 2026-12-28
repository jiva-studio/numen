package indexing_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/version"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textfake"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	importerPlugin = "md.example.importer"
	readerPlugin   = "md.example.reader"
	talkNote       = "---\nid: 01JF8ZQ3WG4E7NTRPY5B2KD6CC\nurl: https://example.org/talks/entropy\n---\n\n# Talk on entropy\n"
	lectureNote    = "---\nid: 01JF8ZQ3WG4E7NTRPY5B2KD6CD\nurl: https://example.org/lectures/heat\n---\n\n# Lecture on heat\n"
)

// versionScene is a vault, its index, and the text versions recorded for its files with the files
// the plugins keep for them.
type versionScene struct {
	db      *scanIndex
	v       domain.Vault
	folders *textfake.Folders
	orphans textversion.TrashVersions
}

func newVersionScene(t *testing.T, notes map[string]string) *versionScene {
	t.Helper()
	db := openIndex(t)
	folders := &textfake.Folders{}
	return &versionScene{
		db: db, v: vaulttest.NewVault(t, notes), folders: folders,
		orphans: textversion.NewTrashVersions(
			version.NewIndexVersions(db.Vaults().TextVersions()), folders, vaultreader.Readers{}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()},
		),
	}
}

func (s *versionScene) putVersion(t *testing.T, path, pluginID, key string) domain.TextVersion {
	t.Helper()
	file := key + ".jsonl"
	if _, err := s.folders.WriteTextFile(t.Context(), pluginID, file, []domain.TextSegment{{Text: "The heat death of the universe."}}); err != nil {
		t.Fatal(err)
	}
	textVersion := domain.TextVersion{
		Path: path, PluginID: pluginID, Key: key, Kind: domain.TextKind(key), File: file,
		InputHash: "input", TextHash: "text", CreateTime: time.Date(2026, 4, 2, 10, 0, 0, 0, time.UTC),
	}
	if err := s.db.Vaults().TextVersions().SaveVersion(t.Context(), s.v.ID, textVersion); err != nil {
		t.Fatal(err)
	}
	return textVersion
}

func (s *versionScene) getVersions(t *testing.T, path string) []domain.TextVersion {
	t.Helper()
	found, err := s.db.Vaults().TextVersions().GetVersions(t.Context(), s.v.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func (s *versionScene) hasFile(t *testing.T, textVersion domain.TextVersion) bool {
	t.Helper()
	_, err := s.folders.ReadTextFile(t.Context(), textVersion.PluginID, textVersion.File)
	if errors.Is(err, textdomain.ErrNoText) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	return true
}

func (s *versionScene) scan(t *testing.T) {
	t.Helper()
	runScan(t, indexing.NewScanWithVersions(scanner(vaultreader.Readers{}, s.db), s.orphans), s.v)
}

func (s *versionScene) refresh(t *testing.T, paths ...string) {
	t.Helper()
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: s.db.Vaults().Repository(), Notes: s.db.Notes().Repository(),
		Queries: s.db.Chunks().Sources(), Sources: s.db.Chunks().Sources(), Now: testsupport.GetMachine(),
		Ledger: indexing.NewLedger(), Versions: s.orphans,
	})
	if _, err := refresh.Execute(t.Context(), s.v, paths); err != nil {
		t.Fatal(err)
	}
}

func (s *versionScene) indexTexts(t *testing.T) {
	t.Helper()
	readers := vaultreader.Readers{}
	texts := indexing.NewIndex(indexing.IndexDeps{
		Readers: readers, Sources: s.db.Chunks().Sources(), Records: s.db.Chunks().Sources(), Backlog: s.db.Chunks().Sources(), Lookup: s.db.Chunks().Sources(),
		Texts: testsupport.Texts{Readers: readers}, Versions: s.orphans,
	})
	if _, err := texts.Execute(t.Context(), s.v); err != nil {
		t.Fatal(err)
	}
}

func (s *versionScene) remove(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(s.v.Path, filepath.FromSlash(path))); err != nil {
		t.Fatal(err)
	}
}

func (s *versionScene) requireGone(t *testing.T, path string, textVersion ...domain.TextVersion) {
	t.Helper()
	if left := s.getVersions(t, path); len(left) != 0 {
		t.Errorf("%s keeps the text versions %+v", path, left)
	}
	for _, one := range textVersion {
		if s.hasFile(t, one) {
			t.Errorf("the folder of %s keeps the file %s of the version %s of %s", one.PluginID, one.File, one.Key, path)
		}
	}
}

func (s *versionScene) requirePresent(t *testing.T, textVersion domain.TextVersion) {
	t.Helper()
	if found := s.getVersions(t, textVersion.Path); len(found) != 1 || found[0].GetID() != textVersion.GetID() {
		t.Errorf("%s has the text versions %+v, want its %s", textVersion.Path, found, textVersion.Key)
	}
	if !s.hasFile(t, textVersion) {
		t.Errorf("the folder of %s lost the file %s of %s", textVersion.PluginID, textVersion.File, textVersion.Path)
	}
}

func TestAScanRemovesTheTextVersionsOfANoteDeletedWhileTheAppWasOff(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Links/Talk.md": talkNote, "Links/Lecture.md": lectureNote})
	s.scan(t)
	transcript := s.putVersion(t, "Links/Talk.md", importerPlugin, "transcript")
	article := s.putVersion(t, "Links/Talk.md", readerPlugin, "article")
	lecture := s.putVersion(t, "Links/Lecture.md", importerPlugin, "lecture")

	s.remove(t, "Links/Talk.md")
	s.scan(t)

	s.requireGone(t, "Links/Talk.md", transcript, article)
	s.requirePresent(t, lecture)
}

func TestARefreshRemovesTheTextVersionsOfANoteDeletedDuringASession(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Links/Talk.md": talkNote, "Links/Lecture.md": lectureNote})
	s.scan(t)
	transcript := s.putVersion(t, "Links/Talk.md", importerPlugin, "transcript")
	article := s.putVersion(t, "Links/Talk.md", readerPlugin, "article")
	lecture := s.putVersion(t, "Links/Lecture.md", importerPlugin, "lecture")

	s.remove(t, "Links/Talk.md")
	s.refresh(t, "Links/Talk.md")

	s.requireGone(t, "Links/Talk.md", transcript, article)
	s.requirePresent(t, lecture)
}

func TestARefreshRemovesTheTextVersionsOfEveryFileInARemovedFolder(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Scans/Index.md": "# Scans\n", "Links/Lecture.md": lectureNote})
	writeFile(t, s.v, "Scans/2026/page.pdf", "%PDF-1.7 scanned page of the lecture notes")
	s.scan(t)
	s.indexTexts(t)
	recognition := s.putVersion(t, "Scans/2026/page.pdf", readerPlugin, "recognition")
	lecture := s.putVersion(t, "Links/Lecture.md", importerPlugin, "lecture")

	s.remove(t, "Scans")
	s.refresh(t, "Scans")

	s.requireGone(t, "Scans/2026/page.pdf", recognition)
	s.requirePresent(t, lecture)
}

func TestAScanRemovesTheTextVersionsAtTheOldPathOfAMoveItDidNotRecognize(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Inbox/Lecture.md": "# Lecture\n\nNotes on the second law.\n"})
	s.scan(t)
	transcript := s.putVersion(t, "Inbox/Lecture.md", importerPlugin, "transcript")

	s.remove(t, "Inbox/Lecture.md")
	writeFile(t, s.v, "Lectures/Lecture.md", "# Lecture\n\nNotes on the second law, revised.\n")
	s.scan(t)

	s.requireGone(t, "Inbox/Lecture.md", transcript)
	if found := s.getVersions(t, "Lectures/Lecture.md"); len(found) != 0 {
		t.Errorf("the note at the new path has the text versions %+v", found)
	}
}

func TestAScanKeepsTheTextVersionsOfANoteItFollowedToItsNewPath(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Links/Talk.md": talkNote})
	s.scan(t)
	transcript := s.putVersion(t, "Links/Talk.md", importerPlugin, "transcript")

	moveFile(t, s.v, "Links/Talk.md", "Archive/Talk.md")
	s.scan(t)

	transcript.Path = "Archive/Talk.md"
	s.requirePresent(t, transcript)
}

func TestAFileRenamedOnDiskKeepsItsTextVersions(t *testing.T) {
	t.Parallel()
	const from, to = "Scans/Morning.pdf", "Scans/Heron.pdf"
	for name, read := range map[string]func(t *testing.T, s *versionScene){
		"during a session":      func(t *testing.T, s *versionScene) { t.Helper(); s.refresh(t, from, to) },
		"while the app was off": func(t *testing.T, s *versionScene) { t.Helper(); s.indexTexts(t) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newVersionScene(t, map[string]string{"Index.md": "# Index\n"})
			writeFile(t, s.v, from, "%PDF-1.7 a scanned page about herons")
			s.scan(t)
			s.indexTexts(t)
			recognition := s.putVersion(t, from, readerPlugin, "recognition")

			moveFile(t, s.v, from, to)
			read(t, s)

			recognition.Path = to
			s.requirePresent(t, recognition)
			if left := s.getVersions(t, from); len(left) != 0 {
				t.Errorf("the old path keeps the text versions %+v", left)
			}
		})
	}
}

func TestTextDiscoveryRemovesTheTextVersionsOfAFileDeletedWhileTheAppWasOff(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Index.md": "# Index\n"})
	writeFile(t, s.v, "Scans/a.pdf", "%PDF-1.7 the first scanned page")
	writeFile(t, s.v, "Scans/b.pdf", "%PDF-1.7 the second scanned page")
	s.scan(t)
	s.indexTexts(t)
	first := s.putVersion(t, "Scans/a.pdf", readerPlugin, "first")
	second := s.putVersion(t, "Scans/b.pdf", readerPlugin, "second")

	s.remove(t, "Scans/a.pdf")
	s.indexTexts(t)

	s.requireGone(t, "Scans/a.pdf", first)
	s.requirePresent(t, second)
}

func TestTheSweepRemovesTheTextVersionsOfPathsMissingFromTheIndex(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Links/Lecture.md": lectureNote})
	writeFile(t, s.v, "Scans/new.pdf", "%PDF-1.7 a scan no pass has recorded yet")
	s.scan(t)
	orphan := s.putVersion(t, "Links/Talk.md", importerPlugin, "transcript")
	folderOrphan := s.putVersion(t, "Talks/2025/Keynote.md", readerPlugin, "article")
	lecture := s.putVersion(t, "Links/Lecture.md", importerPlugin, "lecture")
	unrecorded := s.putVersion(t, "Scans/new.pdf", readerPlugin, "recognition")
	trashed := s.putVersion(t, ".trash/Links/Old.md", importerPlugin, "old")

	sweep := indexing.NewSweepVersions(vaultreader.Readers{}, s.db.Chunks().Sources(), s.orphans, ".trash")
	if err := sweep.Execute(t.Context(), s.v); err != nil {
		t.Fatal(err)
	}

	s.requireGone(t, "Links/Talk.md", orphan)
	s.requireGone(t, "Talks/2025/Keynote.md", folderOrphan)
	s.requirePresent(t, lecture)
	s.requirePresent(t, unrecorded)
	s.requirePresent(t, trashed)
}
