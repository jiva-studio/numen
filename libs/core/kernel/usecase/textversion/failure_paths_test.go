package textversion_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
)

const otherTrashedPath = ".trash/books/other.pdf"

// blockedMoves is a move exclusion that cannot be taken.
type blockedMoves struct{}

func (blockedMoves) ExcludeMoves(context.Context, domain.Vault) (func(), error) {
	return nil, errBroken
}

func newTrash(s *scene, broken *faults) textversion.TrashVersions {
	return textversion.NewTrashVersions(
		faultyStores{store: s.repo, faults: broken}, faultyFiles{files: s.folders, faults: broken},
		faultyReaders{readers: fileReaders(s.files), faults: broken}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()},
	)
}

func (s *scene) trashTwoFiles(t *testing.T) (domain.TextVersion, domain.TextVersion) {
	t.Helper()
	first := s.trashScan(t)
	second := first
	second.Path = otherTrashedPath
	second.File = "other.jsonl"
	if _, err := s.folders.WriteTextFile(t.Context(), second.PluginID, second.File, []domain.TextSegment{{Text: "other"}}); err != nil {
		t.Fatal(err)
	}
	writer, err := s.repo.OpenVersionWriter(s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.SaveVersion(t.Context(), second); err != nil {
		t.Fatal(err)
	}
	return first, second
}

func TestDeletingTrashedVersionsFailsWithTheStoreOrVaultThatFails(t *testing.T) {
	for _, operation := range []string{"open reader", "get versions under", "open vault", "open writer", "open files"} {
		s := newScene(t)
		s.trashScan(t)
		broken := &faults{}
		broken.fail(operation)

		if err := newTrash(s, broken).DeleteUnder(t.Context(), s.vault, ".trash", nil); !errors.Is(err, errBroken) {
			t.Errorf("%s: err = %v, want the failure", operation, err)
		}
		if got := s.getTrashedVersions(t); len(got) != 1 {
			t.Errorf("%s: the trash has %d versions, want 1 kept", operation, len(got))
		}
	}
}

func TestDeletingTrashedVersionsFailsWhenTheMovesCannotBeExcluded(t *testing.T) {
	s := newScene(t)
	s.trashScan(t)
	trash := textversion.NewTrashVersions(s.repo, s.folders, fileReaders(s.files), blockedMoves{})

	if err := trash.DeleteUnder(t.Context(), s.vault, ".trash", nil); !errors.Is(err, errBroken) {
		t.Errorf("err = %v, want the failure to hold back the moves", err)
	}
	if got := s.getTrashedVersions(t); len(got) != 1 {
		t.Errorf("the trash has %d versions, want 1 kept", len(got))
	}
}

func TestAVersionThatCannotBeRemovedDoesNotStopTheOthers(t *testing.T) {
	s := newScene(t)
	first, second := s.trashTwoFiles(t)
	broken := &faults{}
	broken.fail("remove version " + first.Path)

	err := newTrash(s, broken).DeleteUnder(t.Context(), s.vault, ".trash", nil)

	if !errors.Is(err, errBroken) {
		t.Errorf("err = %v, want the failure to remove the first version", err)
	}
	if got := s.getTrashedVersions(t); len(got) != 1 || got[0].Path != first.Path {
		t.Errorf("the trash has %+v, want the first version alone", got)
	}
	if !s.folders.has(first.PluginID+"/"+first.File) || s.folders.has(second.PluginID+"/"+second.File) {
		t.Error("want the file of the first version kept and the file of the second deleted")
	}
}

func TestAVersionFileThatCannotBeDeletedDoesNotStopTheOthers(t *testing.T) {
	s := newScene(t)
	first, second := s.trashTwoFiles(t)
	broken := &faults{}
	broken.fail("delete file " + first.PluginID + "/" + first.File)

	err := newTrash(s, broken).DeleteUnder(t.Context(), s.vault, ".trash", nil)

	if !errors.Is(err, errBroken) {
		t.Errorf("err = %v, want the failure to delete the first file", err)
	}
	if s.folders.has(second.PluginID + "/" + second.File) {
		t.Error("the file of the second version was kept")
	}
}

func TestDeletingAtTheRootKeepsTheVersionsOfAFileThatIsThereAndDeletesTheRest(t *testing.T) {
	s := newScene(t)
	s.trashScan(t)

	if err := newTrash(s, &faults{}).DeleteUnder(t.Context(), s.vault, "", nil); err != nil {
		t.Fatal(err)
	}

	if got := s.getTrashedVersions(t); len(got) != 0 {
		t.Errorf("the trash still has %+v", got)
	}
	if _, ok := s.findVersion(t, s.getReaderVersion()); !ok {
		t.Error("the version of the scan, which is still there, was deleted")
	}
}

func TestACommandWithAnUnreadableConditionHasNoItemsAndAnError(t *testing.T) {
	s := newScene(t)
	s.requestText(t)
	broken := plugin.CommandEntry{PluginID: ocr, Command: manifest.Command{ID: "recognition.create", When: "version.isLive &&"}}
	menu, _ := newMenu(t, s, broken)

	items, err := menu.ListVersionItems(t.Context(), s.vault, scanPath, broken)

	if err == nil || items != nil {
		t.Errorf("ListVersionItems = %+v, %v, want no items and an error", items, err)
	}
}

func TestTheVersionItemsFailWithTheStoreThatFails(t *testing.T) {
	s, broken := newFaultyScene(t)
	s.requestText(t)
	proofread := getProofreadCommand()
	menu, recorder := newMenu(t, s, proofread)
	broken.fail("get versions")

	_, itemsErr := menu.ListVersionItems(t.Context(), s.vault, scanPath, proofread)
	_, everyErr := menu.ListEveryVersion(t.Context(), s.vault, scanPath)
	_, runErr := menu.RunVersionItem(t.Context(), s.vault, scanPath, proofread, s.getReaderVersion())

	for name, err := range map[string]error{"ListVersionItems": itemsErr, "ListEveryVersion": everyErr, "RunVersionItem": runErr} {
		if !errors.Is(err, errBroken) {
			t.Errorf("%s: err = %v, want the failure of the store", name, err)
		}
	}
	if len(recorder.ran) != 0 {
		t.Errorf("ran %+v, want nothing", recorder.ran)
	}
}

func TestEveryVersionIsListedWithTheLiveOneAlone(t *testing.T) {
	s := newScene(t)
	s.requestText(t)
	s.runEntry(t, ocr)
	menu, _ := newMenu(t, s)
	listing, err := s.versions.Texts.ListVersions(t.Context(), s.vault, scanPath, s.getContentHash())
	if err != nil {
		t.Fatal(err)
	}

	items, err := menu.ListEveryVersion(t.Context(), s.vault, scanPath)

	if err != nil || len(items) != 2 {
		t.Fatalf("ListEveryVersion = %+v, %v, want two items", items, err)
	}
	for _, item := range items {
		if item.IsLive != (item.Version == listing.Live) {
			t.Errorf("item %s is live %v, want live only for %s", item.Version, item.IsLive, listing.Live)
		}
	}
}

func TestDeletingAVersionTheFileDoesNotHaveThroughTheItemsIsInvalid(t *testing.T) {
	s := newScene(t)
	s.requestText(t)
	menu, _ := newMenu(t, s)

	err := menu.DeleteVersion(t.Context(), s.vault, scanPath, domain.NewTextVersionID(ocr, "missing"))

	if !errors.Is(err, textdomain.ErrInvalidVersion) {
		t.Errorf("err = %v, want ErrInvalidVersion", err)
	}
}

func TestANilListenerStopsTheNotices(t *testing.T) {
	s := newScene(t)
	s.versions.Changes.SetListener(nil)

	s.requestText(t)

	if got := s.listener.take(); len(got) != 0 {
		t.Errorf("reported %v, want nothing", got)
	}
}

func TestAFileWhoseLiveVersionCouldNotBeFoundIsReportedOnTheNextCheck(t *testing.T) {
	s, broken := newFaultyScene(t)
	s.requestText(t)
	broken.fail("open hashes")
	s.requestText(t)
	broken.clear()
	s.listener.take()

	if err := s.versions.Changes.ReportFilesChanged(t.Context(), s.vault, []string{scanPath}); err != nil {
		t.Fatal(err)
	}

	if got, want := s.listener.take(), []string{scanPath}; !slices.Equal(got, want) {
		t.Errorf("reported %v, want %v", got, want)
	}
}

func TestAFileThatCannotBeCheckedDoesNotStopTheOthers(t *testing.T) {
	const badPath = "books/bad.pdf"
	s, broken := newFaultyScene(t)
	s.requestText(t)
	s.listener.take()
	s.files[scanPath] = []byte("%PDF scan, second printing")
	broken.fail("get versions " + badPath)

	err := s.versions.Changes.ReportFilesChanged(t.Context(), s.vault, []string{badPath, scanPath})

	if !errors.Is(err, errBroken) {
		t.Errorf("err = %v, want the failure to read the versions of %s", err, badPath)
	}
	if got, want := s.listener.take(), []string{scanPath}; !slices.Equal(got, want) {
		t.Errorf("reported %v, want %v", got, want)
	}
}

func TestTheContentHashFailsAsUnreadableWithTheFailureOfTheVault(t *testing.T) {
	for _, operation := range []string{"stat", "open", "read stream", "close"} {
		s, broken := newFaultyScene(t)
		broken.fail(operation)

		hash, err := s.versions.Texts.GetContentHash(t.Context(), s.vault, scanPath)

		if hash != "" || !errors.Is(err, textdomain.ErrFileUnreadable) || !errors.Is(err, errBroken) {
			t.Errorf("%s: GetContentHash = %q, %v, want no hash and an unreadable file with the failure", operation, hash, err)
		}
	}
}

func TestTheContentHashFailsWithTheStoreOfHashesThatFails(t *testing.T) {
	s, broken := newFaultyScene(t)
	broken.fail("open hashes")

	if _, err := s.versions.Texts.GetContentHash(t.Context(), s.vault, scanPath); !errors.Is(err, errBroken) {
		t.Errorf("err = %v, want the failure of the store", err)
	}
}

func TestACanceledContentHashFailsWithTheCancellationAndNotAsUnreadable(t *testing.T) {
	s, broken := newFaultyScene(t)
	broken.fail("stat")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.versions.Texts.GetContentHash(ctx, s.vault, scanPath)

	if !errors.Is(err, context.Canceled) || errors.Is(err, textdomain.ErrFileUnreadable) {
		t.Errorf("err = %v, want the cancellation alone", err)
	}
}

func TestAHashThatCannotBeRecordedIsReturnedUnlessTheCallWasCanceled(t *testing.T) {
	s, broken := newFaultyScene(t)
	s.repo.addScannedSource(s.vault.ID, scanPath, int64(len(s.files[scanPath])), getFilesTime())
	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	broken.fail("save hash")
	live, liveErr := s.versions.Texts.GetContentHash(t.Context(), s.vault, scanPath)
	_, canceledErr := s.versions.Texts.GetContentHash(canceled, s.vault, scanPath)
	broken.clear()
	recorded, recordedErr := s.versions.Texts.GetContentHash(canceled, s.vault, scanPath)

	if recorded != s.getContentHash() || recordedErr != nil {
		t.Errorf("a canceled call whose hash was recorded = %q, %v, want the hash", recorded, recordedErr)
	}
	if live != s.getContentHash() || liveErr != nil {
		t.Errorf("a hash that could not be recorded = %q, %v, want the hash", live, liveErr)
	}
	if !errors.Is(canceledErr, context.Canceled) {
		t.Errorf("a canceled call whose hash could not be recorded: err = %v, want the cancellation", canceledErr)
	}
}

func TestARecordWithoutAHashIsNotCurrent(t *testing.T) {
	l := newLookup(t)
	l.repo.addSource(l.vault.ID, textdomain.ContentHash{
		Path: atlasPath, Size: int64(len(getAtlasContent())), ModTime: getAtlasTime(), FileID: 4242,
		HashTime: getAtlasTime().Add(time.Hour),
	})

	if got, want := l.getHash(t), domain.HashContent(getAtlasContent()); got != want {
		t.Errorf("GetContentHash = %q, want %q", got, want)
	}
}

func TestTheLiveTextOfAFileFailsWithTheStoreOrVaultThatFails(t *testing.T) {
	for _, operation := range []string{"stat", "get versions"} {
		s, broken := newFaultyScene(t)
		s.requestText(t)
		broken.fail(operation)
		fileText := textversion.NewFileText(s.versions.Texts, s.versions.Versions)

		_, isLive, err := fileText.ReadLiveText(t.Context(), s.vault, scanPath)

		if isLive || !errors.Is(err, errBroken) {
			t.Errorf("%s: ReadLiveText = %v, %v, want not live and the failure", operation, isLive, err)
		}
	}
}

// failingFolders is the plugin folders whose operation fails.
type failingFolders struct {
	folderStores
	operation string
}

func (s failingFolders) Open(v domain.Vault, pluginID string) (pluginport.PluginStoreReader, error) {
	if s.operation == "open" {
		return nil, errBroken
	}
	inner, err := s.folderStores.Open(v, pluginID)
	return failingFolder{PluginStoreReader: inner, operation: s.operation}, err
}

func (s failingFolders) DeleteFolder(ctx context.Context, v domain.Vault, pluginID string) error {
	if s.operation == "delete" {
		return errBroken
	}
	return s.folderStores.DeleteFolder(ctx, v, pluginID)
}

type failingFolder struct {
	pluginport.PluginStoreReader
	operation string
}

func (s failingFolder) List(ctx context.Context) ([]plugin.StoreFile, error) {
	if s.operation == "list" {
		return nil, errBroken
	}
	return s.PluginStoreReader.List(ctx)
}

func TestThePluginDataFailsWithTheFolderThatFails(t *testing.T) {
	s := newScene(t)
	s.runEntry(t, ocr)
	for _, operation := range []string{"open", "list"} {
		data := textversion.NewPluginData(s.versions.Versions, failingFolders{folderStores: folderStores{files: s.folders}, operation: operation})

		if _, err := data.GetPluginData(t.Context(), s.vault, ocr); !errors.Is(err, errBroken) {
			t.Errorf("%s: err = %v, want the failure of the folder", operation, err)
		}
		if err := data.DeletePluginData(t.Context(), s.vault, ocr); !errors.Is(err, errBroken) {
			t.Errorf("delete after %s: err = %v, want the failure of the folder", operation, err)
		}
	}
	data := textversion.NewPluginData(s.versions.Versions, failingFolders{folderStores: folderStores{files: s.folders}, operation: "delete"})

	if err := data.DeletePluginData(t.Context(), s.vault, ocr); !errors.Is(err, errBroken) {
		t.Errorf("delete: err = %v, want the failure of the folder", err)
	}
	if listing, err := s.versions.Texts.ListVersions(t.Context(), s.vault, scanPath, s.getContentHash()); err != nil || len(listing.Versions) != 1 {
		t.Errorf("after a failed delete the scan has %+v, %v, want its version kept", listing, err)
	}
}
