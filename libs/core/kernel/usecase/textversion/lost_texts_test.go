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

func (s *scene) newFileLists(plugins textversiontest.InstalledPlugins) textversion.FileLists {
	return textversion.NewFileLists(plugins, s.stores.Index.Vaults().AbsentFiles())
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

func TestTheTextsOfADeletedFileAreDeletedADayLater(t *testing.T) {
	l := newLostScene(t)
	l.deleteScan(t)

	l.deleteLostTexts(t)
	l.requireTexts(t, "on the first day", 2)
	for _, one := range l.stores.ListRecords(t, "") {
		if one.Version.Path != "" || !one.LostTime.Equal(l.clock.Now()) {
			t.Errorf("the record is %+v, want it at no file since %v", one, l.clock.Now())
		}
	}
	l.clock.Advance(24*time.Hour - time.Second)
	l.deleteLostTexts(t)
	l.requireTexts(t, "a second before a day passed", 2)
	l.clock.Advance(time.Second)
	l.deleteLostTexts(t)

	l.requireTexts(t, "after a day", 0)
	if !slices.Equal(l.reported, []domain.VaultID{l.vault.ID}) {
		t.Errorf("reported %v, want the vault once", l.reported)
	}
}

func TestAFileWithTheContentGetsTheLostTextsBack(t *testing.T) {
	l := newLostScene(t)
	size := int64(len(l.files[scanPath]))
	l.deleteScan(t)
	l.deleteLostTexts(t)
	l.stores.SaveSource(t, domain.Source{FileStat: domain.FileStat{Path: copyPath, Size: size, ModTime: getFilesTime()}})
	l.clock.Advance(48 * time.Hour)

	l.deleteLostTexts(t)

	l.requireTexts(t, "with a copy", 2)
	for _, one := range l.stores.ListRecords(t, "") {
		if one.Version.Path != copyPath || !one.LostTime.IsZero() {
			t.Errorf("the record is %+v, want it at %s", one, copyPath)
		}
	}
}

func TestNoTextIsDeletedWhileTheFilesOfTheVaultAreNotKnown(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, l *lostScene){
		"a plugin that lists files is installed": func(_ *testing.T, l *lostScene) {
			l.deps.Files = l.newFileLists(textversiontest.InstalledPlugins{"files.provider"})
		},
		"the plugins are not known": func(_ *testing.T, l *lostScene) {
			l.deps.Files = l.newFileLists(nil)
		},
		"a file is listed and not here": func(t *testing.T, l *lostScene) {
			t.Helper()
			l.list(t, "books/other.pdf", domain.HashContent([]byte("other")), 5)
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLostScene(t)
			change(t, l)
			l.deleteScan(t)

			l.deleteLostTexts(t)
			l.clock.Advance(48 * time.Hour)
			l.deleteLostTexts(t)

			l.requireTexts(t, "two days later", 2)
			if len(l.reported) != 0 {
				t.Errorf("reported %v, want nothing", l.reported)
			}
		})
	}
}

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
	l.clock.Advance(48 * time.Hour)
	l.deleteLostTexts(t)

	l.requireTexts(t, "two days later", 2)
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
	l.clock.Advance(48 * time.Hour)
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
		l.deleteLostTexts(t)
		l.clock.Advance(24 * time.Hour)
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
