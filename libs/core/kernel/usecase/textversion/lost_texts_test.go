package textversion_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"
)

const copyPath = "books/copy.pdf"

// lostScene is a vault whose scan has two texts, and the deletion of the lost ones.
type lostScene struct {
	*scene
	clock    *testsupport.ManualClock
	deps     textversion.LostTextDeps
	faults   *faults
	reported []domain.VaultID
}

func newLostScene(t *testing.T) *lostScene {
	t.Helper()
	s, broken := newFaultyScene(t)
	s.recordScan(t)
	s.requestText(t)
	s.runEntry(t, ocr)
	l := &lostScene{scene: s, clock: testsupport.NewClock(), faults: broken}
	l.deps = textversion.LostTextDeps{
		Texts: s.versions.Texts, Moves: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, Files: s.newFileLists(textversiontest.InstalledPlugins{}),
		Clock:  l.clock,
		Report: func(id domain.VaultID) { l.reported = append(l.reported, id) },
	}
	return l
}

func (s *scene) newFileLists(plugins textversion.InstalledPlugins) textversion.FileLists {
	lists := s.stores.Index.Vaults().AbsentFiles()
	return textversion.NewFileLists(plugins, lists, lists)
}

func (l *lostScene) deleteScan(t *testing.T) {
	t.Helper()
	delete(l.files, scanPath)
	if err := l.stores.Index.Chunks().Sources().RemoveSources(t.Context(), l.vault.ID, domain.KindFile, []string{scanPath}); err != nil {
		t.Fatal(err)
	}
}

func (l *lostScene) deleteLostTexts(t *testing.T) {
	t.Helper()
	if err := textversion.NewDeleteLostTexts(l.deps).Execute(t.Context(), l.vault); err != nil {
		t.Fatal(err)
	}
}

func (l *lostScene) requireTexts(t *testing.T, step string, want int) {
	t.Helper()
	if records, files := l.stores.ListRecords(t, ""), l.stores.ListFiles(t); len(records) != want || len(files) != want {
		t.Errorf("%s: the vault has %d records and %d files of texts, want %d of each", step, len(records), len(files), want)
	}
}

func (l *lostScene) putFileList(t *testing.T) {
	t.Helper()
	if err := l.stores.Index.Vaults().AbsentFiles().PutFileList(t.Context(), l.vault, textversiontest.InstalledPluginID); err != nil {
		t.Fatal(err)
	}
}

func (l *lostScene) putCompleteTime(t *testing.T, at time.Time) {
	t.Helper()
	if err := l.stores.Index.Vaults().AbsentFiles().PutCompleteTime(t.Context(), l.vault, textversiontest.InstalledPluginID, at); err != nil {
		t.Fatal(err)
	}
}

func (l *lostScene) useProvider() {
	l.deps.Files = l.newFileLists(textversiontest.InstalledPlugins{"files.provider"})
}

func TestTheTextsOfADeletedFileAreDeleted(t *testing.T) {
	l := newLostScene(t)
	l.deleteScan(t)

	l.deleteLostTexts(t)

	l.requireTexts(t, "after the pass", 0)
	if !slices.Equal(l.reported, []domain.VaultID{l.vault.ID}) {
		t.Errorf("reported %v, want the vault once", l.reported)
	}
}

func TestAPluginThatNeverListedFilesOfTheVaultKeepsNoText(t *testing.T) {
	provider := textversiontest.InstalledPlugins{"files.provider"}
	for name, plugins := range map[string]textversion.InstalledPlugins{"enabled": provider, "disabled": disabledPlugins{provider}} {
		t.Run(name, func(t *testing.T) {
			l := newLostScene(t)
			l.deps.Files = l.newFileLists(plugins)
			l.deleteScan(t)

			l.deleteLostTexts(t)

			l.requireTexts(t, "after the pass", 0)
		})
	}
}

func TestTheLostTextsWaitForAListThatBeganAfterTheyWereLost(t *testing.T) {
	l := newLostScene(t)
	l.useProvider()
	l.putCompleteTime(t, l.clock.Now().Add(-time.Minute))
	l.deleteScan(t)

	l.deleteLostTexts(t)
	lostTime := l.clock.Now()
	for _, one := range l.stores.ListRecords(t, "") {
		if one.Version.Path != "" || !one.LostTime.Equal(lostTime) {
			t.Errorf("the record is %+v, want it at no file since %v", one, lostTime)
		}
	}
	for _, step := range []struct {
		name string
		at   time.Time
		want int
	}{
		{"a list of before", lostTime.Add(-time.Minute), 2},
		{"a list that began when the texts were lost", lostTime, 2},
		{"a list of a time that did not come", lostTime.Add(time.Hour), 2},
		{"a list that began after", lostTime.Add(time.Second), 0},
	} {
		l.clock.Advance(time.Second)
		l.putCompleteTime(t, step.at)
		if isNeeded, err := textversion.NewDeleteLostTexts(l.deps).IsPassNeeded(t.Context(), l.vault); err != nil || isNeeded != (step.want == 0) {
			t.Errorf("%s: a pass is needed: %v (%v), want %v", step.name, isNeeded, err, step.want == 0)
		}
		l.deleteLostTexts(t)
		l.requireTexts(t, step.name, step.want)
	}
}

func TestAFileWithTheContentGetsTheLostTextsBack(t *testing.T) {
	l := newLostScene(t)
	size := int64(len(l.files[scanPath]))
	l.useProvider()
	l.putFileList(t)
	l.deleteScan(t)
	l.deleteLostTexts(t)
	l.stores.SaveSource(t, domain.Source{FileStat: domain.FileStat{Path: copyPath, Size: size, ModTime: getFilesTime()}})
	l.clock.Advance(time.Hour)
	l.putCompleteTime(t, l.clock.Now())

	l.deleteLostTexts(t)

	l.requireTexts(t, "with a copy", 2)
	for _, one := range l.stores.ListRecords(t, "") {
		if one.Version.Path != copyPath || !one.LostTime.IsZero() {
			t.Errorf("the record is %+v, want it at %s", one, copyPath)
		}
	}
}

func TestLostTextsCanBeDeletedAtTheExactTimeOfTheCompleteList(t *testing.T) {
	l := newLostScene(t)
	l.useProvider()
	l.putFileList(t)
	l.deleteScan(t)
	l.deleteLostTexts(t)
	l.clock.Advance(time.Minute)
	l.putCompleteTime(t, l.clock.Now())
	pass := textversion.NewDeleteLostTexts(l.deps)
	if needed, err := pass.IsPassNeeded(t.Context(), l.vault); err != nil || !needed {
		t.Fatalf("pass needed = %v, error = %v", needed, err)
	}
	l.deleteLostTexts(t)
	l.requireTexts(t, "at the time of the complete list", 0)
}

func TestCleanupKeepsLostTextsWhenTheVaultCannotBeChecked(t *testing.T) {
	for _, operation := range []string{"walk", "list files"} {
		l := newLostScene(t)
		l.deleteScan(t)
		l.faults.fail(operation)
		if err := textversion.NewDeleteLostTexts(l.deps).Execute(t.Context(), l.vault); !errors.Is(err, errBroken) {
			t.Errorf("%s: error = %v, want the failure of the vault", operation, err)
		}
		l.requireTexts(t, operation, 2)
		if len(l.reported) != 0 {
			t.Errorf("%s: reported %v", operation, l.reported)
		}
	}
}

func TestCleanupKeepsOnlyTextsWhoseContentIsStillPresent(t *testing.T) {
	l := newLostScene(t)
	size := len(l.files[scanPath])
	l.deleteScan(t)
	l.files[copyPath] = make([]byte, size)
	l.deleteLostTexts(t)
	l.requireTexts(t, "with unrelated content", 0)
}

func TestLostTextCheckPropagatesStoreFailures(t *testing.T) {
	l := newLostScene(t)
	l.deleteScan(t)
	pass := textversion.NewDeleteLostTexts(l.deps)
	for _, operation := range []string{"open lost", "list lost", "open vault"} {
		l.faults.fail(operation)
		if needed, err := pass.IsPassNeeded(t.Context(), l.vault); needed || !errors.Is(err, errBroken) {
			t.Errorf("%s: needed = %v, error = %v", operation, needed, err)
		}
		l.faults.clear()
	}
}

func TestLostTextRecoveryPropagatesPathErrors(t *testing.T) {
	l := newLostScene(t)
	size := int64(len(l.files[scanPath]))
	l.useProvider()
	l.putFileList(t)
	l.deleteScan(t)
	l.deleteLostTexts(t)
	l.stores.SaveSource(t, domain.Source{FileStat: domain.FileStat{Path: copyPath, Size: size, ModTime: getFilesTime()}})
	pass := textversion.NewDeleteLostTexts(l.deps)
	for _, operation := range []string{"list paths", "open writer", "set path"} {
		l.faults.fail(operation)
		if err := pass.Execute(t.Context(), l.vault); !errors.Is(err, errBroken) {
			t.Errorf("%s: recovery error = %v", operation, err)
		}
		l.faults.clear()
	}
}

func TestNoTextIsDeletedWhileTheFilesOfTheVaultAreNotKnown(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, l *lostScene){
		"a plugin that lists files stated no time": func(t *testing.T, l *lostScene) {
			t.Helper()
			l.useProvider()
			l.putFileList(t)
		},
		"a plugin that lists files is disabled": func(t *testing.T, l *lostScene) {
			t.Helper()
			l.deps.Files = l.newFileLists(disabledPlugins{textversiontest.InstalledPlugins{"files.provider"}})
			l.putCompleteTime(t, l.clock.Now().Add(30*time.Minute))
		},
		"the plugins are not known": func(_ *testing.T, l *lostScene) {
			l.deps.Files = l.newFileLists(textversiontest.InstalledPlugins(nil))
		},
		"a file is listed by a plugin that is not installed": func(t *testing.T, l *lostScene) {
			t.Helper()
			l.list(t, "books/other.pdf", domain.HashContent([]byte("other")), 5)
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLostScene(t)
			change(t, l)
			l.deleteScan(t)

			l.deleteLostTexts(t)
			l.clock.Advance(time.Hour)
			l.deleteLostTexts(t)

			l.requireTexts(t, "an hour later", 2)
			if len(l.reported) != 0 {
				t.Errorf("reported %v, want nothing", l.reported)
			}
		})
	}
}

type disabledPlugins struct {
	textversiontest.InstalledPlugins
}

func (disabledPlugins) IsPluginEnabled(string) bool { return false }

func (l *lostScene) list(t *testing.T, path, hash string, size int64) {
	t.Helper()
	listed := vault.AbsentFile{Path: path, Size: size, Hash: hash, Mtime: getFilesTime(), Provider: "org.example.sync"}
	if err := l.stores.Index.Vaults().AbsentFiles().PutAbsentFiles(t.Context(), l.vault, []vault.AbsentFile{listed}); err != nil {
		t.Fatal(err)
	}
}

func TestTheTextsOfAFileTheVaultOnlyListsAreNotLost(t *testing.T) {
	l := newLostScene(t)
	hash, size := l.getContentHash(), int64(len(l.files[scanPath]))
	l.deleteScan(t)
	l.list(t, copyPath, hash, size)

	l.deleteLostTexts(t)

	for _, one := range l.stores.ListRecords(t, "") {
		if !one.LostTime.IsZero() {
			t.Errorf("the record %+v is lost, want it for %s", one, copyPath)
		}
	}
}

// ignoredFile is a vault with a file at one path that it does not list, as a file in its trash.
type ignoredFile struct {
	vaultport.VaultReaders
	path string
}

func (r ignoredFile) Open(v domain.Vault) (vaultport.VaultReader, error) {
	inner, err := r.VaultReaders.Open(v)
	return ignoringReader{VaultReader: inner, path: r.path}, err
}

type ignoringReader struct {
	vaultport.VaultReader
	path string
}

func (r ignoringReader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if path == r.path {
		return domain.FileStat{}, edit.ErrNotANote
	}
	return r.VaultReader.StatFile(ctx, path)
}

func TestTheTextsOfAFileInTheTrashAreNotLost(t *testing.T) {
	l := newLostScene(t)
	readers := ignoredFile{VaultReaders: fileReaders(l.files), path: scanPath}
	l.deps.Texts = textversiontest.NewTextVersions(l.stores.Versions, l.stores.Files, l.plugins, readers, steppingClock()).Texts
	l.deleteScan(t)

	l.deleteLostTexts(t)

	l.requireTexts(t, "after the pass", 2)
	if got := l.stores.ListRecords(t, scanPath); len(got) != 2 {
		t.Errorf("the file in the trash has the texts %+v, want both", got)
	}
}

func TestATextThatWaitsForItsFileIsNotLost(t *testing.T) {
	l := newLostScene(t)
	files, err := l.stores.Files.Open(l.vault)
	if err != nil {
		t.Fatal(err)
	}
	waiting := textdomain.Record{
		Version: domain.TextVersion{PluginID: pdfReader, Key: "k", Kind: kindPage, InputHash: "ab12", CreateTime: getFilesTime()},
		Root:    textdomain.Root{Size: 7, Hash: "ab12"}, WriteTime: getFilesTime().Add(time.Hour),
	}
	name, err := files.WriteTextFile(t.Context(), waiting, []domain.TextSegment{{Text: "of a book on its way"}})
	if err != nil {
		t.Fatal(err)
	}
	readArrivedFiles(t, l.scene, l.newReadFiles())

	l.deleteLostTexts(t)

	if !l.hasFile(t, name) {
		t.Error("the text of a file that did not come yet was deleted")
	}
}

// blockedMoves is a move exclusion that cannot be taken.
type blockedMoves struct{}

func (blockedMoves) ExcludeMoves(context.Context, domain.Vault) (func(), error) {
	return nil, errBroken
}

func TestDeletingLostTextsFailsWithTheStoreOrVaultThatFails(t *testing.T) {
	for _, operation := range []string{"open lost", "list lost", "open reader", "get versions under", "open vault", "set lost"} {
		l := newLostScene(t)
		l.deleteScan(t)
		l.faults.fail(operation)

		if err := textversion.NewDeleteLostTexts(l.deps).Execute(t.Context(), l.vault); !errors.Is(err, errBroken) {
			t.Errorf("%s: err = %v, want the failure", operation, err)
		}
		l.requireTexts(t, operation, 2)
	}
	for _, operation := range []string{"open writer", "open files", "delete file", "remove version"} {
		l := newLostScene(t)
		l.deleteScan(t)
		l.faults.fail(operation)

		if err := textversion.NewDeleteLostTexts(l.deps).Execute(t.Context(), l.vault); !errors.Is(err, errBroken) {
			t.Errorf("%s: err = %v, want the failure", operation, err)
		}
	}
}

func TestNoTextIsLostWhileTheMovesCannotBeExcluded(t *testing.T) {
	l := newLostScene(t)
	l.deleteScan(t)
	l.deps.Moves = blockedMoves{}

	err := textversion.NewDeleteLostTexts(l.deps).Execute(t.Context(), l.vault)

	if !errors.Is(err, errBroken) {
		t.Errorf("err = %v, want the failure to hold back the moves", err)
	}
	if got := l.stores.ListRecords(t, scanPath); len(got) != 2 {
		t.Errorf("%s has the texts %+v, want both", scanPath, got)
	}
}

func TestATextStaysWhileAFileThatCannotBeReadCanHaveItsContent(t *testing.T) {
	l := newLostScene(t)
	size := len(l.files[scanPath])
	l.deleteScan(t)
	l.files[copyPath] = make([]byte, size)
	l.faults.fail("stat " + copyPath)

	l.deleteLostTexts(t)

	l.requireTexts(t, "with a file that cannot be read", 2)
}

func TestTheReportOfACompleteListWakesAPassOverALostText(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(t *testing.T, l *lostScene)
		want   int
	}{
		"nothing is lost": {func(t *testing.T, l *lostScene) { t.Helper(); l.putCompleteTime(t, l.clock.Now()) }, 0},
		"a file was deleted and its text is not marked": {func(t *testing.T, l *lostScene) {
			t.Helper()
			l.putCompleteTime(t, l.clock.Now())
			l.deleteScan(t)
		}, 1},
		"a file is in the trash": {func(t *testing.T, l *lostScene) {
			t.Helper()
			l.putCompleteTime(t, l.clock.Now())
			l.deleteScan(t)
			l.faults.fail("stat " + scanPath)
		}, 0},
		"a text is lost": {func(t *testing.T, l *lostScene) {
			t.Helper()
			l.putFileList(t)
			l.deleteScan(t)
			l.deleteLostTexts(t)
			l.clock.Advance(time.Second)
			l.putCompleteTime(t, l.clock.Now())
		}, 1},
		"the list is older than the loss": {func(t *testing.T, l *lostScene) {
			t.Helper()
			l.putCompleteTime(t, l.clock.Now().Add(-time.Second))
			l.deleteScan(t)
			l.deleteLostTexts(t)
		}, 0},
		"the texts cannot be read": {func(t *testing.T, l *lostScene) {
			t.Helper()
			l.putCompleteTime(t, l.clock.Now())
			l.faults.fail("open lost")
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLostScene(t)
			l.useProvider()
			tc.change(t, l)
			var woken []domain.VaultID

			report := textversion.NewCompleteListReport(textversion.NewDeleteLostTexts(l.deps), func(id domain.VaultID) { woken = append(woken, id) })
			report.Report(t.Context(), l.vault)

			if len(woken) != tc.want {
				t.Errorf("woken for %v, want %d", woken, tc.want)
			}
		})
	}
}
