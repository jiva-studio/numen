package container_test

import (
	"cmp"
	"context"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/searchwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textstore"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	tidesPath  = "Books/Tides.epub"
	heronPath  = "Talks/Heron.mp3"
	bookReader = "org.example.reader"
	tidesWords = "The tide comes in twice a day and covers the path along the lower rocks."
	heronWords = "The heron stands in the reeds until a fish passes."
	notePath   = "Reading list.md"
	fileLister = "files.provider"
)

func getSharedFiles() map[string]string {
	return map[string]string{tidesPath: "PK the pages of the tides", heronPath: "ID3 the voice of the heron"}
}

type vaultList []domain.Vault

func (l vaultList) List() ([]domain.Vault, error) { return l, nil }

// shoreModel is a model of eight dimensions that knows the sea and the birds.
type shoreModel struct {
	t       *testing.T
	isAlone bool
}

func (shoreModel) Describe() searchsource.Description {
	return searchsource.Description{Name: "shore-small", Width: 8, SourceRecipe: "mean"}
}

func (m shoreModel) Embed(_ context.Context, texts []string) ([][]float32, error) {
	if m.isAlone {
		m.t.Errorf("the device embedded %q, want the vectors of the other device", texts)
	}
	vectors := make([][]float32, len(texts))
	for i, one := range texts {
		vectors[i] = getShoreVector(one)
	}
	return vectors, nil
}

func getShoreVector(text string) []float32 {
	made := []float32{0.1, 0.1, 0.1, 0.1, 0.1, 0.1, 0.1, 0.1}
	for word, axis := range map[string]int{"tide": 0, "ocean": 0, "heron": 1, "bird": 1, "garden": 2} {
		if strings.Contains(strings.ToLower(text), word) {
			made[axis] = 1
		}
	}
	return made
}

func embedQueries(_ context.Context, queries []string) ([][]float32, error) {
	vectors := make([][]float32, len(queries))
	for i, one := range queries {
		vectors[i] = getShoreVector(one)
	}
	return vectors, nil
}

// syncedDevice is one device with its own index and copy of a vault, over the parts the application is made of.
type syncedDevice struct {
	db      *container.Index
	vault   domain.Vault
	plan    vaultwiring.IndexPlan
	parts   vaultwiring.Parts
	vectors vaultwiring.VectorFiles
	source  *sourcefake.Source
	clock   *testsupport.ManualClock
}

func openSyncedDevice(t *testing.T, model shoreModel, files map[string]string, capabilities ...string) *syncedDevice {
	t.Helper()
	cfg := newCloudInstallation(t, capabilities...)
	clock := testsupport.NewClockAt(testsupport.GetMachine().Now())
	cfg.SetClock(clock)
	db, err := container.OpenIndex(cfg.Config, cfg.Resources, t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	content := map[string]string{notePath: "# Reading list\n\nTo read in the garden.\n"}
	maps.Copy(content, files)
	d := &syncedDevice{db: db, vault: vaulttest.NewVault(t, content), clock: clock}
	d.plan, d.parts = container.OpenIndexedVault(cfg, db)
	d.source = sourcefake.Wrap(model).UseNearest(search.NewFindNearest(db.Chunks().Search()).Execute)
	d.source.Queries = embedQueries
	described := model.Describe()
	if err := db.Chunks().VectorIndex().FitVectors(t.Context(), described.Width, described.Recipe(), described.String()); err != nil {
		t.Fatal(err)
	}
	d.vectors = vaultwiring.NewVectorFiles(d.parts, db, vaultList{d.vault}, func() (vector.Recipe, bool) {
		return vector.Recipe{Key: described.Recipe(), Name: described.String(), Width: described.Width}, true
	}, vaultwiring.VectorReports{Changed: func(domain.VaultID) {}, Imported: func(domain.VaultID) {}})
	return d
}

func openReadingComputer(t *testing.T) *syncedDevice {
	t.Helper()
	computer := openReadingDevice(t, fileLister)
	computer.putFileList(t)
	return computer
}

func openReadingDevice(t *testing.T, capabilities ...string) *syncedDevice {
	t.Helper()
	computer := openSyncedDevice(t, shoreModel{t: t}, getSharedFiles(), capabilities...)
	stores := textstore.NewStores(computer.db.DB, computer.vault)
	texts := textversiontest.NewVersionsOfAnyPlugin(stores.Versions, stores.Files, stores.Readers, stores.Clock)
	texts.PutText(t, computer.vault, tidesPath, bookReader, "book", tidesWords)
	texts.PutText(t, computer.vault, heronPath, bookReader, "speech", heronWords)
	computer.index(t)
	if err := computer.vectors.Keep.WriteLeaving(t.Context()); err != nil {
		t.Fatal(err)
	}
	return computer
}

func openPhone(t *testing.T, files map[string]string) *syncedDevice {
	t.Helper()
	phone := openSyncedDevice(t, shoreModel{t: t, isAlone: true}, files, fileLister)
	phone.putFileList(t)
	return phone
}

func (d *syncedDevice) index(t *testing.T) vaultreading.IndexResult {
	t.Helper()
	if _, err := vaultwiring.SearchScan(d.plan, d.db).Execute(t.Context(), d.vault); err != nil {
		t.Fatal(err)
	}
	texts, err := vaultwiring.IndexTexts(d.plan, d.db, d.vault, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := texts.Execute(t.Context(), d.vault)
	if err != nil {
		t.Fatal(err)
	}
	embed, err := vaultwiring.SearchEmbed(d.plan, d.db, d.source, d.vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := embed.EmbedWithProgress(t.Context(), d.vault, nil, func(path, _ string) bool { return path == notePath }); err != nil {
		t.Fatal(err)
	}
	return result
}

func (d *syncedDevice) list(t *testing.T, provider string, files map[string]string) {
	t.Helper()
	var entries []vault.AbsentFile
	for path, content := range files {
		entries = append(entries, vault.AbsentFile{
			Path: path, Size: int64(len(content)), Mtime: testsupport.GetEpoch(), Hash: domain.HashContent([]byte(content)), Provider: provider,
		})
	}
	if err := d.parts.AbsentFiles.PutAbsentFiles(t.Context(), d.vault, entries); err != nil {
		t.Fatal(err)
	}
}

func (d *syncedDevice) putFileList(t *testing.T) {
	t.Helper()
	if err := d.db.Vaults().AbsentFiles().PutFileList(t.Context(), d.vault, cloudPlugin); err != nil {
		t.Fatal(err)
	}
}

func (d *syncedDevice) completeList(t *testing.T) {
	t.Helper()
	at := d.clock.Advance(time.Minute)
	if err := d.db.Vaults().AbsentFiles().PutCompleteTime(t.Context(), d.vault, cloudPlugin, at); err != nil {
		t.Fatal(err)
	}
	d.clock.Advance(time.Minute)
}

func (d *syncedDevice) requireTexts(t *testing.T, step string, want int) {
	t.Helper()
	if got := d.listTexts(t); len(got) != want {
		t.Errorf("%s: the texts are %v, want %d", step, got, want)
	}
}

func (d *syncedDevice) copyDeclaredFiles(t *testing.T, from *syncedDevice) {
	t.Helper()
	for _, entry := range settingsadapter.GetVaultData(settingsadapter.NewAppDeclaration()) {
		mask := filepath.Join(".numen", filepath.FromSlash(entry.Files))
		held, sent := listMatchingFiles(t, d.vault, mask), listMatchingFiles(t, from.vault, mask)
		for _, name := range held {
			if !slices.Contains(sent, name) {
				if err := os.Remove(filepath.Join(d.vault.Path, name)); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, name := range sent {
			raw, err := os.ReadFile(filepath.Join(from.vault.Path, name))
			if err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(d.vault.Path, name)
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (d *syncedDevice) receive(t *testing.T, from *syncedDevice) {
	t.Helper()
	d.copyDeclaredFiles(t, from)
	report := func(err error) { t.Errorf("the arrived files: %v", err) }
	vaultwiring.NewKeepTextFiles(d.parts.TextVersions, vaultList{d.vault}, d.parts.Clock).ReadArrived(t.Context(), report)
	d.vectors.Keep.ReadArrived(t.Context(), report)
}

func listMatchingFiles(t *testing.T, v domain.Vault, mask string) []string {
	t.Helper()
	names, err := fs.Glob(os.DirFS(v.Path), filepath.ToSlash(mask))
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func (d *syncedDevice) search(t *testing.T, query string) []domain.SearchResult {
	t.Helper()
	searching := searchwiring.BuildPluginSearch(
		vaultwiring.NewTextSearch(d.plan, 0), d.db, vaultwiring.SourceAccess{SearchSource: d.source}, editor.SearchTasks{Tasks: &taskList{}}, nil,
	)
	found, err := searching.SearchText(t.Context(), d.vault, plugin.SearchResultQuery{Query: query})
	if err != nil {
		t.Fatal(err)
	}
	for i := range found {
		found[i].ChunkID = ""
	}
	return found
}

func (d *syncedDevice) listFound(t *testing.T, query string) []string {
	t.Helper()
	var paths []string
	for _, one := range d.search(t, query) {
		if one.VersionID != "" {
			paths = append(paths, one.Path)
		}
	}
	return paths
}

func (d *syncedDevice) requireFound(t *testing.T, query, path string) {
	t.Helper()
	if found := d.listFound(t, query); !slices.Contains(found, path) {
		t.Errorf("%q found the texts of %v, want %s", query, found, path)
	}
}

func (d *syncedDevice) requireAllVectorsUsed(t *testing.T) {
	t.Helper()
	names := listMatchingFiles(t, d.vault, ".numen/"+vector.FilesFolder+"/*.db")
	if len(names) == 0 {
		t.Error("no file of vectors arrived")
	}
	for _, name := range names {
		used, total, err := d.db.Vaults().VectorFiles().ListUsedHashes(t.Context(), d.vault.ID, strings.TrimPrefix(name, ".numen/"))
		if err != nil || total == 0 || len(used) != total {
			t.Errorf("%d of the %d vectors of %s have a chunk (%v), want all", len(used), total, name, err)
		}
	}
	missing, err := d.db.Chunks().Vectors().GetUnembeddedChunks(t.Context(), d.vault.ID, shoreModel{}.Describe().Recipe(), chunk.Cursor{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range missing {
		if one.Path != notePath {
			t.Errorf("a chunk of %s has no vector", one.Path)
		}
	}
}

func (d *syncedDevice) readWholeText(t *testing.T, path string) string {
	t.Helper()
	listed, err := d.parts.TextVersions.Texts.ListFileVersions(t.Context(), d.vault, path)
	if err != nil || len(listed.Versions) != 1 {
		t.Fatalf("%s has the versions %+v (%v), want one", path, listed, err)
	}
	page, err := d.parts.TextVersions.Texts.GetTextPage(t.Context(), d.vault, path, listed.Live, "")
	if err != nil {
		t.Fatal(err)
	}
	var words strings.Builder
	for _, one := range page.Segments {
		words.WriteString(one.Text)
	}
	return words.String()
}

func (d *syncedDevice) listTexts(t *testing.T) []string {
	t.Helper()
	return textstore.NewStores(d.db.DB, d.vault).ListFiles(t)
}

func TestLineConfidenceSynchronizesWithTheTextFile(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	computer := openSyncedDevice(t, shoreModel{t: t}, getSharedFiles())
	computer.index(t)
	stores := textstore.NewStores(computer.db.DB, computer.vault)
	texts := textversiontest.NewVersionsOfAnyPlugin(stores.Versions, stores.Files, stores.Readers, stores.Clock)
	content := getSharedFiles()[tidesPath]
	put := plugin.TextPut{
		Path: tidesPath, Key: "pages", Kind: "recognition", InputHash: domain.HashContent([]byte(content)), InputSize: int64(len(content)),
		Segments: []domain.TextSegment{
			{Text: "First ", Selector: `{"page":1}`, LineConfidence: &domain.LineConfidence{Length: 5, Score: 0}},
			{Text: "Second\n\n", Selector: `{"page":1}`, LineConfidence: &domain.LineConfidence{Length: 6, Score: 0.875}},
		},
	}
	version, err := texts.PutVersion(ctx, computer.vault, bookReader, put)
	if err != nil {
		t.Fatal(err)
	}
	computer.index(t)
	phone := openPhone(t, getSharedFiles())
	phone.receive(t, computer)
	phone.index(t)
	page, err := phone.parts.TextVersions.Texts.GetTextPage(ctx, phone.vault, tidesPath, version.GetID(), "")
	if err != nil || !reflect.DeepEqual(page.Segments, put.Segments) {
		t.Fatalf("phone segments = %+v, error = %v", page.Segments, err)
	}
}

func TestTheTextsOfAComputerAreFoundOnAPhoneWithoutAReader(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		name         string
		isDownloaded bool
	}{{"downloaded", true}, {"only listed", false}} {
		t.Run(one.name, func(t *testing.T) {
			t.Parallel()
			computer := openReadingComputer(t)
			var downloaded map[string]string
			if one.isDownloaded {
				downloaded = getSharedFiles()
			}
			phone := openPhone(t, downloaded)
			if !one.isDownloaded {
				phone.list(t, cloudPlugin, getSharedFiles())
			}
			phone.receive(t, computer)
			phone.index(t)

			phone.requireAllVectorsUsed(t)
			for query, path := range map[string]string{"the ocean": tidesPath, "a bird": heronPath, "lower rocks": tidesPath, "reeds": heronPath} {
				want := computer.search(t, query)
				if got := phone.search(t, query); !reflect.DeepEqual(got, want) {
					t.Errorf("%q found %+v on the phone, want %+v as on the computer", query, got, want)
				}
				phone.requireFound(t, query, path)
			}
			for path, words := range map[string]string{tidesPath: tidesWords, heronPath: heronWords} {
				if got := phone.readWholeText(t, path); got != words {
					t.Errorf("the text of %s is %q, want %q", path, got, words)
				}
			}
		})
	}
}

func TestATextIsFoundOnceItsFileIsListed(t *testing.T) {
	t.Parallel()
	computer, phone := openReadingComputer(t), openPhone(t, nil)
	phone.receive(t, computer)
	phone.index(t)
	if found := phone.listFound(t, "tide"); len(found) != 0 {
		t.Fatalf("the texts of %v were found before their files were listed", found)
	}

	phone.list(t, cloudPlugin, getSharedFiles())
	phone.index(t)

	phone.requireFound(t, "tide", tidesPath)
	computer.receive(t, phone)
	computer.index(t)
	computer.requireFound(t, "tide", tidesPath)
	computer.requireFound(t, "heron", heronPath)
}

func TestATextThatArrivesAfterItsFileWasIndexedIsRead(t *testing.T) {
	t.Parallel()
	computer, phone := openReadingComputer(t), openPhone(t, getSharedFiles())
	phone.index(t)

	phone.receive(t, computer)
	phone.index(t)

	phone.requireFound(t, "tide", tidesPath)
	phone.requireAllVectorsUsed(t)
}

func TestDownloadingAListedFileKeepsItsChunks(t *testing.T) {
	t.Parallel()
	computer, phone := openReadingComputer(t), openPhone(t, nil)
	phone.list(t, cloudPlugin, getSharedFiles())
	phone.receive(t, computer)
	phone.index(t)

	for path, content := range getSharedFiles() {
		target := filepath.Join(phone.vault.Path, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := phone.parts.AbsentFiles.RemoveAbsentFiles(t.Context(), phone.vault, []string{tidesPath, heronPath}); err != nil {
		t.Fatal(err)
	}
	result := phone.index(t)

	if result.Extracted != 0 {
		t.Errorf("the download cut %d files again", result.Extracted)
	}
	phone.requireFound(t, "tide", tidesPath)
	phone.requireAllVectorsUsed(t)
}

func TestAFileChangedOnAnotherDeviceIsNotFoundByItsOldText(t *testing.T) {
	t.Parallel()
	computer, phone := openReadingComputer(t), openPhone(t, nil)
	phone.list(t, cloudPlugin, getSharedFiles())
	phone.receive(t, computer)
	phone.index(t)

	phone.list(t, cloudPlugin, map[string]string{tidesPath: "PK the second edition"})
	phone.index(t)

	if found := phone.listFound(t, "tide"); slices.Contains(found, tidesPath) {
		t.Errorf("the second edition was found by the text of the first")
	}
	phone.requireFound(t, "heron", heronPath)
}

func TestAnUnknownListOfFilesDeletesNoText(t *testing.T) {
	t.Parallel()
	for name, forget := range map[string]func(t *testing.T, phone *syncedDevice){
		"the list was not read yet": func(*testing.T, *syncedDevice) {},
		"the provider cannot serve": func(t *testing.T, phone *syncedDevice) {
			t.Helper()
			phone.list(t, "org.example.removed", getSharedFiles())
		},
		"the provider stopped serving": func(t *testing.T, phone *syncedDevice) {
			t.Helper()
			phone.list(t, cloudPlugin, getSharedFiles())
			phone.index(t)
			phone.list(t, "org.example.removed", getSharedFiles())
		},
		"the vault was unlinked": func(t *testing.T, phone *syncedDevice) {
			t.Helper()
			phone.list(t, cloudPlugin, getSharedFiles())
			phone.index(t)
			if err := phone.parts.AbsentFiles.RemoveAbsentFiles(t.Context(), phone.vault, []string{tidesPath, heronPath}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			computer, phone := openReadingComputer(t), openPhone(t, nil)
			phone.receive(t, computer)
			forget(t, phone)

			opening := vaultwiring.CreateVaultOpener(phone.parts, phone.db).Begin(
				t.Context(), phone.vault, nil, func(err error) { t.Errorf("the opening reported %v", err) },
			)
			if _, err := opening.Read(t.Context(), nil); err != nil {
				t.Fatal(err)
			}
			phone.index(t)

			if got, want := phone.listTexts(t), computer.listTexts(t); !slices.Equal(got, want) {
				t.Fatalf("the phone has the texts %v, want %v", got, want)
			}
			phone.list(t, cloudPlugin, getSharedFiles())
			phone.index(t)
			phone.requireFound(t, "tide", tidesPath)
		})
	}
}

func (d *syncedDevice) deleteBook(t *testing.T) {
	t.Helper()
	if err := os.Remove(filepath.Join(d.vault.Path, filepath.FromSlash(tidesPath))); err != nil {
		t.Fatal(err)
	}
	refresh := vaultwiring.CreateRefresh(d.parts, d.db, d.db.Notes().Repository())
	if _, err := refresh.Execute(t.Context(), d.vault, []string{tidesPath}); err != nil {
		t.Fatal(err)
	}
	d.index(t)
}

// The list of the provider is not known to be complete, so another device can still have the book.
func TestABookDeletedOnOneDeviceIsFoundOnTheOtherThatHasIt(t *testing.T) {
	t.Parallel()
	first, second := openReadingComputer(t), openPhone(t, getSharedFiles())
	second.receive(t, first)
	second.index(t)
	second.deleteBook(t)

	first.receive(t, second)
	first.index(t)

	if got := second.listFound(t, "tide"); slices.Contains(got, tidesPath) {
		t.Error("the device that deleted the book finds it")
	}
	first.requireFound(t, "tide", tidesPath)
	if got := first.readWholeText(t, tidesPath); got != tidesWords {
		t.Errorf("the text of the book is %q, want %q", got, tidesWords)
	}
}

func TestTheTextOfADeletedBookIsDeletedOnBothDevices(t *testing.T) {
	t.Parallel()
	first, second := openReadingComputer(t), openPhone(t, getSharedFiles())
	second.receive(t, first)
	second.index(t)
	second.completeList(t)
	second.deleteBook(t)
	second.requireTexts(t, "the list is older than the loss", 2)
	first.deleteBook(t)
	first.requireTexts(t, "the provider never listed all files", 2)

	second.completeList(t)
	second.index(t)
	second.requireTexts(t, "the device that listed all files", 1)
	first.receive(t, second)
	first.index(t)

	first.requireTexts(t, "the other device", 1)
	first.requireFound(t, "heron", heronPath)
	second.requireFound(t, "heron", heronPath)
}

func TestTheTextOfAListedFileStaysAfterACompleteList(t *testing.T) {
	t.Parallel()
	computer, phone := openReadingComputer(t), openPhone(t, nil)
	phone.list(t, cloudPlugin, getSharedFiles())
	phone.receive(t, computer)
	phone.index(t)

	phone.completeList(t)
	phone.index(t)

	phone.requireTexts(t, "both files are listed", 2)
	phone.requireFound(t, "tide", tidesPath)
}

func TestTheTextOfADeletedBookIsDeletedOnADeviceWithoutAFileList(t *testing.T) {
	t.Parallel()
	computer := openReadingDevice(t)

	computer.deleteBook(t)

	computer.requireTexts(t, "the book is deleted", 1)
	computer.requireFound(t, "heron", heronPath)
}

func TestTheTextOfADeletedBookIsDeletedInAVaultTheProviderNeverListed(t *testing.T) {
	t.Parallel()
	computer := openReadingDevice(t, fileLister)

	computer.deleteBook(t)

	computer.requireTexts(t, "the book is deleted", 1)
	computer.requireFound(t, "heron", heronPath)
}

func TestTheTextsOfTheFilesOfAProviderAreDeletedWithItsList(t *testing.T) {
	t.Parallel()
	const removed = "org.example.removed"
	computer := openReadingComputer(t)
	phone := openSyncedDevice(t, shoreModel{t: t, isAlone: true}, map[string]string{heronPath: getSharedFiles()[heronPath]}, fileLister)
	phone.list(t, removed, map[string]string{tidesPath: getSharedFiles()[tidesPath]})
	phone.receive(t, computer)
	phone.index(t)
	phone.requireTexts(t, "the removed provider lists the book", 2)

	var reported []string
	isWoken := false
	remove := vaultwiring.NewRemoveFileList(
		phone.parts, phone.db, textversiontest.InstalledPlugins{fileLister},
		func(_ domain.VaultID, paths []string) { reported = append(reported, paths...) }, func(domain.VaultID) { isWoken = true },
	)
	paths, err := remove.Remove(t.Context(), phone.vault, removed)
	if err != nil {
		t.Fatal(err)
	}
	if err := remove.Report(t.Context(), phone.vault, paths); err != nil {
		t.Fatal(err)
	}
	if !isWoken || !slices.Equal(reported, []string{tidesPath}) {
		t.Errorf("the pass was woken: %v, and the files %q were reported, want %s", isWoken, reported, tidesPath)
	}
	if found := phone.listFound(t, "tide"); slices.Contains(found, tidesPath) {
		t.Error("the book is found after its list was removed")
	}
	phone.index(t)

	phone.requireTexts(t, "the list is removed", 1)
	phone.requireFound(t, "heron", heronPath)
}

func TestATextRecordedRightBeforeAQuitIsReadByTheNextPass(t *testing.T) {
	t.Parallel()
	computer, phone := openReadingComputer(t), openPhone(t, getSharedFiles())
	phone.index(t)
	phone.copyDeclaredFiles(t, computer)

	for _, name := range phone.listTexts(t) {
		vaultwiring.NewTextArrival(phone.parts.TextVersions)(t.Context(), phone.vault, text.DataID, text.FilesFolder+"/"+name)
	}
	phone.vectors.Keep.ReadArrived(t.Context(), func(err error) { t.Errorf("the arrived files: %v", err) })
	phone.index(t)

	phone.requireFound(t, "tide", tidesPath)
	phone.requireFound(t, "heron", heronPath)
}

func TestBothCopiesOfABookAreFoundWhileItsTextGrows(t *testing.T) {
	t.Parallel()
	const copied, moreWords = "Books/Tides (copy).epub", "A heron waits on the lower rocks."
	content := getSharedFiles()[tidesPath]
	computer := openSyncedDevice(t, shoreModel{t: t}, map[string]string{tidesPath: content, copied: content})
	computer.index(t)
	stores := textstore.NewStores(computer.db.DB, computer.vault)
	texts := textversiontest.NewVersionsOfAnyPlugin(stores.Versions, stores.Files, stores.Readers, stores.Clock)
	put := plugin.TextPut{
		Path: tidesPath, Key: "book", Kind: "book-text", InputHash: domain.HashContent([]byte(content)), InputSize: int64(len(content)),
		Segments: []domain.TextSegment{{Text: tidesWords + "\n"}}, IsPartial: true,
	}

	for _, step := range []struct {
		query    string
		kept     int
		segments []domain.TextSegment
	}{{"tide", 0, put.Segments}, {"heron waits", 1, []domain.TextSegment{{Text: moreWords + "\n"}}}} {
		put.KeptSegmentCount, put.Segments = step.kept, step.segments
		if _, err := texts.PutVersion(t.Context(), computer.vault, bookReader, put); err != nil {
			t.Fatal(err)
		}
		computer.index(t)
		computer.requireFound(t, step.query, tidesPath)
		computer.requireFound(t, step.query, copied)
	}
}

func TestARenamedFileKeepsTheFileOfItsText(t *testing.T) {
	t.Parallel()
	computer, phone := openReadingComputer(t), openPhone(t, nil)
	phone.list(t, cloudPlugin, getSharedFiles())
	phone.receive(t, computer)
	phone.index(t)
	before := statTexts(t, computer)

	const renamed = "Books/High water.epub"
	if err := os.Rename(filepath.Join(computer.vault.Path, tidesPath), filepath.Join(computer.vault.Path, renamed)); err != nil {
		t.Fatal(err)
	}
	computer.index(t)
	if err := phone.parts.AbsentFiles.RemoveAbsentFiles(t.Context(), phone.vault, []string{tidesPath}); err != nil {
		t.Fatal(err)
	}
	phone.list(t, cloudPlugin, map[string]string{renamed: getSharedFiles()[tidesPath]})
	for _, one := range []*syncedDevice{computer, phone} {
		one.completeList(t)
	}
	phone.receive(t, computer)
	phone.index(t)
	computer.receive(t, phone)
	computer.index(t)

	if after := statTexts(t, computer); !slices.Equal(after, before) {
		t.Errorf("the files of the texts are %v after the rename, want %v", after, before)
	}
	for name, one := range map[string]*syncedDevice{"computer": computer, "phone": phone} {
		if found := one.listFound(t, "tide"); !slices.Contains(found, renamed) || slices.Contains(found, tidesPath) {
			t.Errorf("the %s found the tide in %v, want %s", name, found, renamed)
		}
	}
}

func statTexts(t *testing.T, d *syncedDevice) []string {
	t.Helper()
	var states []string
	for _, name := range listMatchingFiles(t, d.vault, ".numen/texts/*") {
		raw, err := os.ReadFile(filepath.Join(d.vault.Path, name))
		if err != nil {
			t.Fatal(err)
		}
		states = append(states, name+" "+domain.HashContent(raw))
	}
	slices.SortFunc(states, cmp.Compare[string])
	return states
}
