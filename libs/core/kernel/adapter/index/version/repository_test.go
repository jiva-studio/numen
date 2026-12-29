package version_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/filechange"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const vaultID domain.VaultID = "01VAULT0000000000000000000"

func openIndex(t *testing.T) *index.DB {
	t.Helper()
	return indexfile.Open(t, domain.Vault{ID: vaultID})
}

func getTime() time.Time { return time.Date(2026, 4, 2, 10, 0, 0, 123, time.UTC) }

func newRecord(path, pluginID, key string) text.Record {
	return text.Record{
		Version: domain.TextVersion{
			Path: path, PluginID: pluginID, Key: key, Kind: "transcript", File: pluginID + "-" + key + "-" + path,
			InputHash: "hash of " + path, TextHash: "h", CreateTime: getTime(),
		},
		Root: text.Root{Size: int64(len(path)), Hash: "hash of " + path}, WriteTime: getTime().Add(time.Hour),
		FileSize: 77, FileTime: getTime().Add(2 * time.Hour),
	}
}

func newPropertyRecord(path, value string) text.Record {
	property := domain.TextSourceProperty{Key: "url", Value: value}
	record := newRecord(path, "p.link", value)
	record.Version.InputHash, record.Version.SourceProperty, record.Root = "", property, text.Root{Property: property}
	return record
}

func save(t *testing.T, db *index.DB, records ...text.Record) {
	t.Helper()
	for _, one := range records {
		if err := db.Vaults().TextVersions().SaveVersion(t.Context(), vaultID, one); err != nil {
			t.Fatal(err)
		}
	}
}

func listPaths(t *testing.T, db *index.DB, under string) []string {
	t.Helper()
	found, err := db.Vaults().TextVersions().ListVersionsUnder(t.Context(), vaultID, under)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, one := range found {
		paths = append(paths, one.Version.Path)
	}
	return paths
}

func requirePaths(t *testing.T, db *index.DB, under string, want ...string) {
	t.Helper()
	if got := listPaths(t, db, under); !slices.Equal(got, want) {
		t.Errorf("under %q there are the versions of %v, want %v", under, got, want)
	}
}

func saveFile(t *testing.T, db *index.DB, path, hash string, size int64) {
	t.Helper()
	source := domain.Source{FileStat: domain.FileStat{Path: path, Kind: domain.KindFile, Size: size, ModTime: getTime()}, ContentHash: hash}
	if err := db.Chunks().Sources().SaveSource(t.Context(), vaultID, source); err != nil {
		t.Fatal(err)
	}
}

func TestSaveVersionReplacesTheRecordOfItsFileInPlace(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	first, second := newRecord("a.mp3", "p.one", "k"), newPropertyRecord("a.mp3", "https://example.com/talk")
	save(t, db, first, second)

	first.Version.TextHash, first.Version.IsPartial = "h2", true
	save(t, db, first)

	got, err := db.Vaults().TextVersions().ListVersionsUnder(t.Context(), vaultID, "a.mp3")
	if err != nil || !reflect.DeepEqual(got, []text.Record{first, second}) {
		t.Errorf("got %+v (%v), want %+v", got, err, []text.Record{first, second})
	}
}

func TestSaveVersionWithoutAPathKeepsTheStoredPath(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	record := newRecord("a.mp3", "p.one", "k")
	save(t, db, record)

	record.Version.Path = ""
	save(t, db, record)

	requirePaths(t, db, "", "a.mp3")
}

func TestListVersionsOfAFolderListsItsFilesAlone(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	save(t, db,
		newRecord(".trash/talks/a.mp3", "p.one", "k"), newRecord(".trash/b.pdf", "p.one", "k"),
		newRecord(".trash-old/c.mp3", "p.one", "k"), newRecord("", "p.one", "k"),
	)

	requirePaths(t, db, ".trash", ".trash/talks/a.mp3", ".trash/b.pdf")
	requirePaths(t, db, "", ".trash/talks/a.mp3", ".trash/b.pdf", ".trash-old/c.mp3", "")
}

func TestMoveVersionsFollowsAFileAndAFolder(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	save(t, db, newRecord("talks/a.mp3", "p.one", "k"), newRecord("talks/old/b.mp3", "p.one", "k"), newRecord("talks-old/c.mp3", "p.one", "k"))
	repo := db.Vaults().TextVersions()

	if err := repo.MoveVersions(t.Context(), vaultID, "talks/a.mp3", "archive/a.mp3"); err != nil {
		t.Fatal(err)
	}
	if err := repo.MoveVersions(t.Context(), vaultID, "talks", "lectures"); err != nil {
		t.Fatal(err)
	}

	requirePaths(t, db, "", "archive/a.mp3", "lectures/old/b.mp3", "talks-old/c.mp3")
}

func TestReleaseVersionsClearsThePathsOfAFolder(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	save(t, db, newRecord("talks/a.mp3", "p.one", "k"), newRecord("talks/old/b.mp3", "p.one", "k"), newRecord("talks-old/c.mp3", "p.one", "k"))

	if err := db.Vaults().TextVersions().ReleaseVersions(t.Context(), vaultID, "talks"); err != nil {
		t.Fatal(err)
	}

	requirePaths(t, db, "", "", "", "talks-old/c.mp3")
}

func TestRemoveVersionRemovesTheRecordOfOneFile(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	first := newRecord("a.mp3", "p.one", "k")
	save(t, db, first, newRecord("b.mp3", "p.one", "k"))

	for range 2 {
		if err := db.Vaults().TextVersions().RemoveVersion(t.Context(), vaultID, first.Version.File); err != nil {
			t.Fatal(err)
		}
	}

	requirePaths(t, db, "", "b.mp3")
}

func TestTheVersionsOfContentAreFoundByItsHashAndSize(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	record := newRecord("a.mp3", "p.one", "k")
	save(t, db, record, newRecord("other.mp3", "p.one", "k"), newPropertyRecord("Talk.md", "https://example.com/talk"))
	repo := db.Vaults().TextVersions()

	got, err := repo.ListContentVersions(t.Context(), vaultID, record.Root.Hash)
	if err != nil || !reflect.DeepEqual(got, []text.Record{record}) {
		t.Errorf("got %+v (%v), want %+v", got, err, record)
	}
	for size, want := range map[int64]bool{record.Root.Size: true, 0: false, 1000: false} {
		if has, err := repo.HasContentSize(t.Context(), vaultID, size); err != nil || has != want {
			t.Errorf("a version of the size %d: %v (%v), want %v", size, has, err, want)
		}
	}
}

func TestTheRootPathsOfContentAreTheFilesHeldAndListedThatCanHaveIt(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	saveFile(t, db, "held.pdf", "aa", 10)
	saveFile(t, db, "hash not known.pdf", "", 10)
	saveFile(t, db, "other content.pdf", "bb", 10)
	saveFile(t, db, "other size.pdf", "", 11)
	listed := []vault.AbsentFile{
		{Path: "listed.pdf", Size: 10, Hash: "AA", Mtime: getTime(), Provider: "org.example.sync"},
		{Path: "listed, other content.pdf", Size: 10, Hash: "bb", Mtime: getTime(), Provider: "org.example.sync"},
	}
	if err := db.Vaults().AbsentFiles().PutAbsentFiles(t.Context(), domain.Vault{ID: vaultID}, listed); err != nil {
		t.Fatal(err)
	}

	got, err := db.Vaults().TextVersions().ListRootPaths(t.Context(), vaultID, []text.Root{{Size: 10, Hash: "aa"}, {Size: 12, Hash: "aa"}, {Size: 11, Hash: "cc"}})

	if want := []string{"hash not known.pdf", "held.pdf", "listed.pdf", "other size.pdf"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v (%v), want %v", got, err, want)
	}
}

func TestTheVersionsOfANoteAreThoseOfItsPropertyAndThoseMadeForIt(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	const talk = "https://example.com/talk"
	note := domain.Note{FileStat: domain.FileStat{Path: "Talk.md", Kind: domain.KindNote, Size: 20, ModTime: getTime()}, Frontmatter: map[string]any{"url": talk}}
	if err := db.Notes().Repository().Save(t.Context(), vaultID, []domain.NoteChunks{{Note: note}}); err != nil {
		t.Fatal(err)
	}
	received, made := newPropertyRecord("", talk), newPropertyRecord("Talk.md", "https://example.com/old")
	save(t, db, received, made, newPropertyRecord("Other.md", "https://example.com/other"))
	repo := db.Vaults().TextVersions()

	got, err := repo.ListNoteVersions(t.Context(), vaultID, "Talk.md")
	if err != nil || !reflect.DeepEqual(got, []text.Record{received, made}) {
		t.Errorf("got %+v (%v), want %+v", got, err, []text.Record{received, made})
	}
	paths, err := repo.ListRootPaths(t.Context(), vaultID, []text.Root{received.Root, {Size: 1, Hash: "aa"}})
	if err != nil || !slices.Equal(paths, []string{"Talk.md"}) {
		t.Errorf("the notes with the property are %v (%v), want Talk.md", paths, err)
	}
}

func listLost(t *testing.T, db *index.DB) []string {
	t.Helper()
	found, err := db.Vaults().TextVersions().ListVersionsWithoutFile(t.Context(), vaultID)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, one := range found {
		files = append(files, one.Version.File)
	}
	return files
}

func TestTheVersionsWithoutAFileAreThoseWhoseRootNoFileCanHave(t *testing.T) {
	t.Parallel()
	const talk = "https://example.com/talk"
	db := openIndex(t)
	with := func(name string, size int64, hash string) text.Record {
		record := newRecord(name, "p.one", "k")
		record.Root = text.Root{Size: size, Hash: hash}
		return record
	}
	lost, lostLink := with("lost", 10, "cc"), newPropertyRecord("Old.md", "https://example.com/old")
	save(t, db, with("held", 10, "aa"), with("hash not known", 11, "aa"), with("listed", 12, "aa"), lost, newPropertyRecord("Talk.md", talk), lostLink)
	saveFile(t, db, "held.pdf", "aa", 10)
	saveFile(t, db, "hash not known.pdf", "", 11)
	listed := vault.AbsentFile{Path: "listed.pdf", Size: 12, Hash: "AA", Mtime: getTime(), Provider: "org.example.sync"}
	if err := db.Vaults().AbsentFiles().PutAbsentFiles(t.Context(), domain.Vault{ID: vaultID}, []vault.AbsentFile{listed}); err != nil {
		t.Fatal(err)
	}
	note := domain.Note{FileStat: domain.FileStat{Path: "Talk.md", Kind: domain.KindNote, Size: 20, ModTime: getTime()}, Frontmatter: map[string]any{"url": talk}}
	if err := db.Notes().Repository().Save(t.Context(), vaultID, []domain.NoteChunks{{Note: note}}); err != nil {
		t.Fatal(err)
	}

	if got, want := listLost(t, db), []string{lost.Version.File, lostLink.Version.File}; !slices.Equal(got, want) {
		t.Errorf("without a file are %v, want %v", got, want)
	}
}

func TestALostVersionIsFiledAtNoFileUntilItGetsAPath(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	record := newRecord("a.mp3", "p.one", "k")
	save(t, db, record)
	repo := db.Vaults().TextVersions()
	requireRecord := func(step, path string, lostTime time.Time) {
		t.Helper()
		got, err := repo.ListVersionsUnder(t.Context(), vaultID, "")
		if err != nil || len(got) != 1 || got[0].Version.Path != path || !got[0].LostTime.Equal(lostTime) {
			t.Errorf("%s: the records are %+v (%v), want one at %q, lost at %v", step, got, err, path, lostTime)
		}
	}

	if err := repo.SetVersionLost(t.Context(), vaultID, record.Version.File, getTime()); err != nil {
		t.Fatal(err)
	}
	requireRecord("after it was lost", "", getTime())
	record.Version.Path = ""
	save(t, db, record)
	requireRecord("after its file was read again", "", getTime())
	if err := repo.SetVersionPath(t.Context(), vaultID, record.Version.File, "b.mp3"); err != nil {
		t.Fatal(err)
	}
	requireRecord("after a file had the content", "b.mp3", time.Time{})
}

func getRecipe(t *testing.T, db *index.DB, path string) string {
	t.Helper()
	found, isKnown, err := db.Chunks().Sources().GetSourceText(t.Context(), vaultID, path)
	if err != nil || !isKnown {
		t.Fatalf("GetSourceText of %s = %v, %v", path, isKnown, err)
	}
	return found.Recipe
}

func TestSaveVersionHasTheFilesOfItsContentReadAgain(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	for path, size := range map[string]int64{"a.pdf": 10, "copy.pdf": 10, "other.pdf": 11} {
		source := domain.Source{
			FileStat: domain.FileStat{Path: path, Kind: domain.KindFile, Size: size, ModTime: getTime()}, ContentHash: "aa", Recipe: "no text",
		}
		if err := db.Chunks().Sources().SaveSource(t.Context(), vaultID, source); err != nil {
			t.Fatal(err)
		}
	}
	record := newRecord("a.pdf", "p.one", "k")
	record.Root = text.Root{Size: 10, Hash: "aa"}

	save(t, db, record)

	for path, want := range map[string]string{"a.pdf": "", "copy.pdf": "", "other.pdf": "no text"} {
		if got := getRecipe(t, db, path); got != want {
			t.Errorf("the recipe of %s is %q, want %q", path, got, want)
		}
	}
}

func TestRecordFilesChangedStoresAnEventOfEachFileOfTheIndex(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	saveFile(t, db, "a.pdf", "aa", 10)
	saveFile(t, db, "b.pdf", "bb", 10)
	head, err := db.Feed().Files().GetHead(t.Context(), vaultID)
	if err != nil {
		t.Fatal(err)
	}

	if err := db.Vaults().TextVersions().RecordFilesChanged(t.Context(), vaultID, []string{"a.pdf", "not indexed.pdf"}); err != nil {
		t.Fatal(err)
	}

	changes, err := db.Feed().Files().ListFileChanges(t.Context(), vaultID, filechange.GetEvents(), head.Cursor.Seq, head.Cursor.Seq+10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Path != "a.pdf" || changes[0].Event != "file.changed" {
		t.Errorf("the feed has %+v, want one change of a.pdf", changes)
	}
}
