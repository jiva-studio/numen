package indexing_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textstore"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	importerPlugin = "md.example.importer"
	readerPlugin   = "md.example.reader"
	talkNote       = "---\nid: 01JF8ZQ3WG4E7NTRPY5B2KD6CC\nurl: https://example.org/talks/entropy\n---\n\n# Talk on entropy\n"
	lectureNote    = "---\nid: 01JF8ZQ3WG4E7NTRPY5B2KD6CD\nurl: https://example.org/lectures/heat\n---\n\n# Lecture on heat and work\n"
)

// versionScene is a vault, its index, and the text versions of its files. The clock is the one a lost text is dated by.
type versionScene struct {
	db    *scanIndex
	v     domain.Vault
	texts *textstore.Stores
	clock *testsupport.ManualClock
}

func newVersionScene(t *testing.T, notes map[string]string) *versionScene {
	t.Helper()
	db, v := openIndex(t), vaulttest.NewVault(t, notes)
	return &versionScene{db: db, v: v, texts: textstore.NewStores(db.DB, v), clock: testsupport.NewClock()}
}

func (s *versionScene) newLostTexts() *textversion.DeleteLostTexts {
	return textversion.NewDeleteLostTexts(textversion.LostTextDeps{
		Texts:  textversiontest.NewVersionsOfAnyPlugin(s.texts.Versions, s.texts.Files, s.texts.Readers, s.texts.Clock).Texts,
		Moves:  vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()},
		Files:  textversion.NewFileLists(textversiontest.InstalledPlugins{}, s.db.Vaults().AbsentFiles(), s.db.Vaults().AbsentFiles()),
		Clock:  s.clock,
		Report: func(domain.VaultID) {},
	})
}

func (s *versionScene) putVersion(t *testing.T, path, pluginID, key string) domain.TextVersion {
	t.Helper()
	return textversiontest.NewVersionsOfAnyPlugin(s.texts.Versions, s.texts.Files, s.texts.Readers, s.texts.Clock).PutText(t, s.v, path, pluginID, key, "The heat death of the universe, "+key+".")
}

func (s *versionScene) getVersions(t *testing.T, path string) []domain.TextVersion {
	t.Helper()
	var found []domain.TextVersion
	for _, one := range s.texts.ListRecords(t, path) {
		found = append(found, one.Version)
	}
	return found
}

func (s *versionScene) hasFile(t *testing.T, textVersion domain.TextVersion) bool {
	t.Helper()
	return slices.Contains(s.texts.ListFiles(t), textVersion.File)
}

func (s *versionScene) scan(t *testing.T) {
	t.Helper()
	runScan(t, scanner(vaultreader.Readers{}, s.db), s.v)
}

func (s *versionScene) refresh(t *testing.T, paths ...string) {
	t.Helper()
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: s.db.Vaults().Repository(), Notes: s.db.Notes().Repository(),
		Queries: s.db.Chunks().Sources(), Sources: s.db.Chunks().Sources(), Now: testsupport.GetMachine(),
		Ledger: indexing.NewLedger(),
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
		Texts: testsupport.Texts{Readers: readers}, DeleteLostTexts: s.newLostTexts().Execute,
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
			t.Errorf("the text %s of %s is still there", one.GetID(), path)
		}
	}
}

func (s *versionScene) requireFiles(t *testing.T, textVersions ...domain.TextVersion) {
	t.Helper()
	for _, one := range textVersions {
		if !s.hasFile(t, one) {
			t.Errorf("the text %s is gone", one.GetID())
		}
	}
}

func (s *versionScene) requirePresent(t *testing.T, textVersion domain.TextVersion) {
	t.Helper()
	if found := s.getVersions(t, textVersion.Path); len(found) != 1 || found[0].GetID() != textVersion.GetID() {
		t.Errorf("%s has the text versions %+v, want its %s", textVersion.Path, found, textVersion.Key)
	}
	if !s.hasFile(t, textVersion) {
		t.Errorf("the text %s of %s is gone", textVersion.GetID(), textVersion.Path)
	}
}

func TestAScanKeepsTheTextsOfANoteItDidNotMeet(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Links/Talk.md": talkNote, "Links/Lecture.md": lectureNote})
	s.scan(t)
	transcript := s.putVersion(t, "Links/Talk.md", importerPlugin, "transcript")
	article := s.putVersion(t, "Links/Talk.md", readerPlugin, "article")
	lecture := s.putVersion(t, "Links/Lecture.md", importerPlugin, "lecture")

	s.remove(t, "Links/Talk.md")
	s.scan(t)

	s.requireFiles(t, transcript, article, lecture)
}

func TestTheTextsOfADeletedNoteAreDeletedByTheNextPass(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Links/Talk.md": talkNote, "Links/Lecture.md": lectureNote})
	s.scan(t)
	transcript := s.putVersion(t, "Links/Talk.md", importerPlugin, "transcript")
	article := s.putVersion(t, "Links/Talk.md", readerPlugin, "article")
	lecture := s.putVersion(t, "Links/Lecture.md", importerPlugin, "lecture")

	s.remove(t, "Links/Talk.md")
	s.refresh(t, "Links/Talk.md")
	s.requireFiles(t, transcript, article)

	s.indexTexts(t)

	s.requireGone(t, "Links/Talk.md", transcript, article)
	s.requirePresent(t, lecture)
}

// The watcher names only the folder, and a file deleted while the app is closed has no event at all.
func TestTheTextsOfTheFilesOfADeletedFolderAreDeletedWithoutAnEventOfThem(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Scans/Index.md": "# Scans\n", "Links/Lecture.md": lectureNote})
	writeFile(t, s.v, "Scans/2026/page.pdf", "%PDF-1.7 scanned page of the lecture notes")
	s.scan(t)
	s.indexTexts(t)
	recognition := s.putVersion(t, "Scans/2026/page.pdf", readerPlugin, "recognition")
	lecture := s.putVersion(t, "Links/Lecture.md", importerPlugin, "lecture")

	s.remove(t, "Scans")
	s.scan(t)
	s.indexTexts(t)

	s.requireGone(t, "Scans/2026/page.pdf", recognition)
	s.requirePresent(t, lecture)
}

func TestATextStaysWhileAFileOfTheVaultHasItsContent(t *testing.T) {
	t.Parallel()
	const page, otherPage = "%PDF-1.7 a page about herons", "%PDF-1.7 another page about reeds"
	for name, tc := range map[string]struct {
		files map[string]string
		read  string
		move  func(t *testing.T, s *versionScene)
		want  string
	}{
		"a copy renamed over the indexed original": {
			files: map[string]string{"Scans/book.pdf": otherPage, "Scans/book (1).pdf": page}, read: "Scans/book (1).pdf",
			move: func(t *testing.T, s *versionScene) {
				t.Helper()
				s.remove(t, "Scans/book.pdf")
				moveFile(t, s.v, "Scans/book (1).pdf", "Scans/book.pdf")
				s.refresh(t, "Scans/book (1).pdf", "Scans/book.pdf")
			},
			want: "Scans/book.pdf",
		},
		"two files with one content renamed together": {
			files: map[string]string{"Scans/a.pdf": page, "Scans/b.pdf": page}, read: "Scans/a.pdf",
			move: func(t *testing.T, s *versionScene) {
				t.Helper()
				moveFile(t, s.v, "Scans/a.pdf", "Birds/a.pdf")
				moveFile(t, s.v, "Scans/b.pdf", "Birds/b.pdf")
				s.refresh(t, "Scans/a.pdf", "Scans/b.pdf", "Birds/a.pdf", "Birds/b.pdf")
			},
			want: "Birds/a.pdf",
		},
		"a copy whose original was deleted before the copy was read": {
			files: map[string]string{"Scans/a.pdf": page}, read: "Scans/a.pdf",
			move: func(t *testing.T, s *versionScene) {
				t.Helper()
				writeFile(t, s.v, "Birds/copy.pdf", page)
				s.refresh(t, "Birds/copy.pdf")
				s.remove(t, "Scans/a.pdf")
				s.refresh(t, "Scans/a.pdf")
			},
			want: "Birds/copy.pdf",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newVersionScene(t, map[string]string{"Index.md": "# Index\n"})
			for path, content := range tc.files {
				writeFile(t, s.v, path, content)
			}
			s.scan(t)
			s.indexTexts(t)
			recognition := s.putVersion(t, tc.read, readerPlugin, "recognition")

			tc.move(t, s)
			s.requireFiles(t, recognition)
			s.indexTexts(t)

			s.requireFiles(t, recognition)
			if live := s.findLiveText(t, tc.want); live != recognition.GetID() {
				t.Errorf("the live text of %s is %q, want %s", tc.want, live, recognition.GetID())
			}
		})
	}
}

func (s *versionScene) findLiveText(t *testing.T, path string) domain.TextVersionID {
	t.Helper()
	texts := textversiontest.NewVersionsOfAnyPlugin(s.texts.Versions, s.texts.Files, s.texts.Readers, s.texts.Clock).Texts
	listed, err := texts.ListFileVersions(t.Context(), s.v, path)
	if err != nil {
		t.Fatal(err)
	}
	return listed.Live
}

func TestAScanFilesNoTextVersionsAtANoteItDidNotRecognizeAsMoved(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Inbox/Lecture.md": "# Lecture\n\nNotes on the second law.\n"})
	s.scan(t)
	transcript := s.putVersion(t, "Inbox/Lecture.md", importerPlugin, "transcript")

	s.remove(t, "Inbox/Lecture.md")
	writeFile(t, s.v, "Lectures/Lecture.md", "# Lecture\n\nNotes on the second law, revised.\n")
	s.scan(t)

	s.requireFiles(t, transcript)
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

func TestTheTextOfAFileDeletedWithoutAnEventIsDeletedByThePass(t *testing.T) {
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

func (s *versionScene) putMadeText(t *testing.T, path string) domain.TextVersion {
	t.Helper()
	if !domain.IsNoteFile(path) {
		return s.putVersion(t, path, readerPlugin, "made")
	}
	texts := textversiontest.NewVersionsOfAnyPlugin(s.texts.Versions, s.texts.Files, s.texts.Readers, s.texts.Clock)
	link := domain.TextSourceProperty{Key: "url", Value: "https://example.org/talks/entropy"}
	return texts.PutPropertyText(t, s.v, path, link, importerPlugin, "Heat flows downhill.")
}

// The watcher tells the removal of the old path before the file at the new one is read.
func TestAMovedFileKeepsItsTextWhileTheIndexHasItAtNeitherPath(t *testing.T) {
	t.Parallel()
	for name, move := range map[string]struct{ from, to, content string }{
		"a scan": {"Scans/a.pdf", "Birds/a.pdf", "%PDF-1.7 a scanned page about herons"},
		"a note": {"Links/Talk.md", "Archive/Talk.md", talkNote},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newVersionScene(t, map[string]string{"Index.md": "# Index\n"})
			writeFile(t, s.v, move.from, move.content)
			s.scan(t)
			s.indexTexts(t)
			made := s.putMadeText(t, move.from)
			moveFile(t, s.v, move.from, move.to)
			s.refresh(t, move.from)

			if err := s.newLostTexts().Execute(t.Context(), s.v); err != nil {
				t.Fatal(err)
			}

			s.requireFiles(t, made)
		})
	}
}

func TestNoTextIsDeletedWhenTheVaultCannotBeReadWhole(t *testing.T) {
	t.Parallel()
	for name, hide := range map[string]func(t *testing.T, s *versionScene){
		"a folder cannot be listed": func(t *testing.T, s *versionScene) {
			t.Helper()
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("chmod 000 does not deny read on Windows or as root")
			}
			locked := filepath.Join(s.v.Path, "Locked")
			if err := os.Mkdir(locked, 0o000); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Chmod(locked, 0o700); err != nil {
					t.Error(err)
				}
			})
			s.remove(t, "Scans/a.pdf")
		},
		"the folder of the vault is empty, as a disk that is not mounted": func(t *testing.T, s *versionScene) {
			t.Helper()
			away := filepath.Join(t.TempDir(), "disk")
			if err := os.Rename(s.v.Path, away); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(s.v.Path, 0o700); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newVersionScene(t, map[string]string{"Index.md": "# Index\n"})
			writeFile(t, s.v, "Scans/a.pdf", "%PDF-1.7 the first scanned page")
			s.scan(t)
			s.indexTexts(t)
			s.putVersion(t, "Scans/a.pdf", readerPlugin, "first")

			hide(t, s)
			s.indexTexts(t)

			if left := s.getVersions(t, ""); len(left) != 1 {
				t.Errorf("the vault has the text versions %+v, want the one of the scan", left)
			}
		})
	}
}

func TestDeletingOneOfTwoCopiesKeepsTheTextUntilTheOtherIsDeleted(t *testing.T) {
	t.Parallel()
	s := newVersionScene(t, map[string]string{"Index.md": "# Index\n"})
	const page = "%PDF-1.7 a page scanned once and filed twice"
	writeFile(t, s.v, "Scans/a.pdf", page)
	writeFile(t, s.v, "Scans/b.pdf", page)
	s.scan(t)
	s.indexTexts(t)
	recognition := s.putVersion(t, "Scans/a.pdf", readerPlugin, "recognition")

	s.remove(t, "Scans/a.pdf")
	s.refresh(t, "Scans/a.pdf")
	s.indexTexts(t)
	s.requireFiles(t, recognition)

	s.remove(t, "Scans/b.pdf")
	s.refresh(t, "Scans/b.pdf")
	s.indexTexts(t)
	s.requireGone(t, "Scans", recognition)
}
