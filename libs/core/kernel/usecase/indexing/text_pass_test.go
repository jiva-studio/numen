package indexing

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
)

type textPassIndex struct {
	sourceport.SourceRepository
	RemovalLookup
	SourceRecords
	SourceBacklog
	existing       map[string]source.Text
	recognized     []source.Text
	stats          map[string]domain.FileStat
	saved          []domain.Source
	extractions    []domain.SourceChunks
	removed        []string
	other          []string
	readErr        error
	saveErr        error
	recognitionErr error
	recipeErr      error
	unchunked      []string
	unchunkedErr   error
	recipeQueries  []domain.SourceKind
}

func (i *textPassIndex) GetFileStats(context.Context, domain.VaultID, domain.SourceKind) (map[string]domain.FileStat, error) {
	return i.stats, i.readErr
}

func (i *textPassIndex) GetRecognizedSources(context.Context, domain.VaultID, domain.SourceKind) ([]source.Text, error) {
	return i.recognized, i.recognitionErr
}

func (i *textPassIndex) GetSourceText(_ context.Context, _ domain.VaultID, path string) (source.Text, bool, error) {
	row, ok := i.existing[path]
	return row, ok, i.readErr
}

func (i *textPassIndex) SaveSource(_ context.Context, _ domain.VaultID, row domain.Source) error {
	i.saved = append(i.saved, row)
	return i.saveErr
}

func (i *textPassIndex) SaveExtraction(_ context.Context, _ domain.VaultID, extraction domain.SourceChunks) error {
	i.extractions = append(i.extractions, extraction)
	return i.saveErr
}

func (i *textPassIndex) RemoveSources(_ context.Context, _ domain.VaultID, _ domain.SourceKind, paths []string) error {
	i.removed = slices.Clone(paths)
	return i.saveErr
}

func (i *textPassIndex) GetSourcesWithOtherRecipe(_ context.Context, _ domain.VaultID, kind domain.SourceKind, _ []string, _ int) ([]string, error) {
	i.recipeQueries = append(i.recipeQueries, kind)
	return i.other, i.recipeErr
}

func (i *textPassIndex) GetUnchunkedSources(context.Context, domain.VaultID, domain.SourceKind, int) ([]string, error) {
	return i.unchunked, i.unchunkedErr
}

type textPassFiles struct {
	textport.VaultTexts
	hasText  map[string]bool
	hash     string
	hashErr  error
	liveErr  error
	checkErr error
	live     domain.TextVersionID
	doc      domain.VersionText
}

func (f textPassFiles) IsTextSource(_ context.Context, path string) (bool, error) {
	return f.hasText[path], f.checkErr
}

func (f textPassFiles) GetContentHash(context.Context, string) (string, error) {
	return f.hash, f.hashErr
}

func (f textPassFiles) GetLiveText(context.Context, string, string) (domain.VersionText, error) {
	return f.doc, f.liveErr
}

func (f textPassFiles) FindLiveVersion(context.Context, string, string) (domain.TextVersionID, error) {
	return f.live, f.liveErr
}

func TestDiscoveryRecordsAbsentFilesOnlyWhenTheyHaveText(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.PutAbsent("listed.pdf", domain.KindFile, 10, 1)
	shelf.PutAbsent("with-text.pdf", domain.KindFile, 20, 1)
	shelf.Put("note.md", domain.KindNote, []byte("note"), 1)
	shelf.Put("plain.md", domain.KindNote, []byte("plain"), 1)
	index := &textPassIndex{}
	on := openVault{files: shelf, texts: textPassFiles{hasText: map[string]bool{"with-text.pdf": true, "note.md": true}}}
	var res vaultreading.IndexResult
	_, notes, err := (discoverer{records: index, sources: index}).discover(t.Context(), libraryfake.GetFirst(), on, &res)
	if err != nil || res.Seen != 2 || res.Recorded != 2 || !slices.Equal(notes, []string{"note.md"}) ||
		len(index.saved) != 1 || index.saved[0].FileStat.Path != "with-text.pdf" {
		t.Errorf("result = %+v, notes = %v, saved = %v, error = %v", res, notes, index.saved, err)
	}
}

func TestDiscoveryStopsWhenAnAbsentFileOrNoteCannotBeChecked(t *testing.T) {
	failure := errors.New("cannot check text")
	for _, kind := range []domain.SourceKind{domain.KindFile, domain.KindNote} {
		shelf := libraryfake.NewLibrary()
		shelf.PutAbsent("unknown", kind, 10, 1)
		index := &textPassIndex{}
		on := openVault{files: shelf, texts: textPassFiles{checkErr: failure}}
		var res vaultreading.IndexResult
		_, _, err := (discoverer{records: index, sources: index}).discover(t.Context(), libraryfake.GetFirst(), on, &res)
		if !errors.Is(err, failure) || res.Seen != 0 || len(index.saved) != 0 {
			t.Errorf("%s: result = %+v, saved = %v, error = %v", kind, res, index.saved, err)
		}
	}
}

func TestDiscoveryRemovesOnlyVanishedFilesInPathOrder(t *testing.T) {
	index := &textPassIndex{}
	stats := map[string]domain.FileStat{"b.pdf": {}, "a.pdf": {}, "kept.pdf": {}}
	var res vaultreading.IndexResult
	err := (discoverer{sources: index}).removeGoneFiles(t.Context(), libraryfake.GetFirst(), openVault{},
		stats, map[string]bool{"kept.pdf": true}, &res)
	if err != nil || res.Removed != 2 || !slices.Equal(index.removed, []string{"a.pdf", "b.pdf"}) {
		t.Errorf("result = %+v, removed = %v, error = %v", res, index.removed, err)
	}
}

func TestDiscoveryReportsReadAndWriteFailuresBeforeRemovingOldFiles(t *testing.T) {
	failure := errors.New("index unavailable")
	shelf := libraryfake.NewLibrary()
	shelf.Put("new.pdf", domain.KindFile, []byte("new"), 1)
	for _, index := range []*textPassIndex{{readErr: failure}, {recognitionErr: failure}, {saveErr: failure}} {
		index.stats = map[string]domain.FileStat{"old.pdf": {Path: "old.pdf", Kind: domain.KindFile}}
		var res vaultreading.IndexResult
		_, _, err := (discoverer{records: index, sources: index}).discover(t.Context(), libraryfake.GetFirst(), openVault{files: shelf}, &res)
		if !errors.Is(err, failure) || len(index.removed) != 0 || res.Recorded != 0 {
			t.Errorf("result = %+v, removed = %v, error = %v", res, index.removed, err)
		}
	}
}

func TestDiscoveryReportsErrorsForRecognizedNotes(t *testing.T) {
	failure := errors.New("cannot read index")
	index := &textPassIndex{recognized: []source.Text{{FileStat: domain.FileStat{Path: "note.md"}}}, readErr: failure}
	d := discoverer{records: index}
	if _, err := d.readNoteStats(t.Context(), libraryfake.GetFirst()); !errors.Is(err, failure) {
		t.Errorf("note lookup returned %v", err)
	}
	index.recognized = nil
	if stats, err := d.readNoteStats(t.Context(), libraryfake.GetFirst()); err != nil || len(stats) != 0 {
		t.Errorf("empty note lookup = %v, %v", stats, err)
	}
}

func TestDiscoveryRechecksKnownFilesOnRebuild(t *testing.T) {
	v := libraryfake.GetFirst()
	ref := domain.FileStat{Path: "book.pdf", Kind: domain.KindFile, Size: 4}
	for _, rebuild := range []bool{false, true} {
		index := &textPassIndex{}
		d := discoverer{sources: index, shouldRebuild: rebuild}
		var res vaultreading.IndexResult
		err := d.recordFile(t.Context(), v, openVault{}, map[string]domain.FileStat{ref.Path: ref}, ref, &res)
		if err != nil || (len(index.saved) == 1) != rebuild || (res.Unchanged == 1) == rebuild {
			t.Errorf("rebuild = %v, result = %+v, writes = %v, error = %v", rebuild, res, index.saved, err)
		}
	}
}

func TestDiscoveryPropagatesLookupAndRemovalErrors(t *testing.T) {
	v := libraryfake.GetFirst()
	failure := errors.New("cannot write index")
	index := &textPassIndex{readErr: failure, saveErr: failure}
	d := discoverer{sources: index, lookup: index}
	previous := domain.FileStat{Path: "book.pdf", Size: 4}
	current := previous
	current.ModTime = time.Unix(1, 0)
	if _, err := d.hasSameContent(t.Context(), v, openVault{}, previous, current); !errors.Is(err, failure) {
		t.Errorf("lookup error = %v", err)
	}
	index.readErr = nil
	if same, err := d.hasSameContent(t.Context(), v, openVault{}, previous, current); err != nil || same {
		t.Errorf("unknown file = %v, %v", same, err)
	}
	var res vaultreading.IndexResult
	if err := d.removeGoneFiles(t.Context(), v, openVault{}, map[string]domain.FileStat{previous.Path: previous}, nil, &res); !errors.Is(err, failure) || res.Removed != 0 {
		t.Errorf("removal result = %+v, error = %v", res, err)
	}
}

func TestOutdatedSourceChecksLiveVersionAndFile(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("book.pdf", domain.KindFile, []byte("book"), 1)
	old := source.Text{FileStat: domain.FileStat{Path: "book.pdf"}, Producer: "old"}
	failure := errors.New("version unavailable")
	for _, tc := range []struct {
		live    domain.TextVersionID
		err     error
		want    bool
		wantErr error
	}{
		{"old", nil, false, nil},
		{"new", nil, true, nil},
		{"", text.ErrNoText, true, nil},
		{"", failure, false, failure},
	} {
		on := openVault{files: shelf, texts: textPassFiles{live: tc.live, liveErr: tc.err}}
		got, err := (outdatedSources{}).isOutdated(t.Context(), on, old)
		if got != tc.want || !errors.Is(err, tc.wantErr) {
			t.Errorf("version %q: outdated = %v, error = %v", tc.live, got, err)
		}
	}
	old.Path = "missing.pdf"
	on := openVault{files: shelf, texts: textPassFiles{liveErr: text.ErrNoText}}
	if got, err := (outdatedSources{}).isOutdated(t.Context(), on, old); got || err != nil {
		t.Errorf("missing file = %v, %v", got, err)
	}
}

func TestOutdatedSourceRecordsOnlySuccessfulUpdates(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("book.pdf", domain.KindFile, []byte("book"), 1)
	old := source.Text{FileStat: domain.FileStat{Path: "book.pdf"}, Producer: "old"}
	index := &textPassIndex{recognized: []source.Text{old}}
	sources := outdatedSources{records: index, sources: index}
	v := libraryfake.GetFirst()
	on := openVault{files: shelf, texts: textPassFiles{live: "new"}}
	var result vaultreading.IndexResult
	failure := errors.New("save failed")
	index.saveErr = failure
	if _, err := sources.dropOutdatedText(t.Context(), v, on, nil, &result); !errors.Is(err, failure) || result.Outdated != 0 {
		t.Errorf("failure = %v, result = %v", err, result)
	}
	index.saveErr = nil
	if err := sources.recordIfOutdated(t.Context(), v, on, old, &result); err != nil || result.Outdated != 1 {
		t.Errorf("update = %v, result = %v", err, result)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := sources.dropOutdatedText(ctx, v, on, nil, &result); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled pass returned %v", err)
	}
}

func TestDiscoverySelectsRecognizedNotesWithOldRecipes(t *testing.T) {
	index := &textPassIndex{
		recognized: []source.Text{{FileStat: domain.FileStat{Path: "known.md"}}, {FileStat: domain.FileStat{Path: "gone.md"}}},
		stats:      map[string]domain.FileStat{"known.md": {Path: "known.md"}, "plain.md": {Path: "plain.md"}},
		other:      []string{"known.md", "plain.md", "gone.md"},
	}
	v := libraryfake.GetFirst()
	stats, err := (discoverer{records: index}).readNoteStats(t.Context(), v)
	if err != nil || len(stats) != 1 || stats["known.md"].Path != "known.md" {
		t.Fatalf("stats = %v, error = %v", stats, err)
	}
	paths, err := (cutter{backlog: index}).getNotePathsToCut(t.Context(), v, stats, []string{"new.md"}, nil)
	if err != nil || !slices.Equal(paths, []string{"new.md", "known.md"}) {
		t.Errorf("paths = %v, error = %v", paths, err)
	}
}

func TestDiscoveryDistinguishesTouchedFilesFromChangedContent(t *testing.T) {
	previous := domain.FileStat{Path: "book.pdf", Kind: domain.KindFile, Size: 4}
	current := previous
	current.ModTime = time.Unix(1, 0)
	for _, tc := range []struct {
		name    string
		row     source.Text
		hash    string
		hasSame bool
	}{
		{"same content", source.Text{ContentHash: "a"}, "a", true},
		{"different content", source.Text{ContentHash: "a"}, "b", false},
		{"no recorded hash", source.Text{}, "", false},
	} {
		index := &textPassIndex{existing: map[string]source.Text{current.Path: tc.row}}
		var res vaultreading.IndexResult
		err := (discoverer{sources: index, lookup: index}).recordFile(t.Context(), libraryfake.GetFirst(),
			openVault{texts: textPassFiles{hash: tc.hash}}, map[string]domain.FileStat{previous.Path: previous}, current, &res)
		if err != nil || (res.Unchanged == 1) != tc.hasSame || (len(index.saved) == 0) != tc.hasSame {
			t.Errorf("%s: result = %+v, saved = %v, error = %v", tc.name, res, index.saved, err)
		}
	}
}

func TestTextPassRereadsOnlyNotesWhoseVersionWasIndexed(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("note.md", domain.KindNote, []byte("note"), 1)
	for _, producer := range []string{"", "ocr/scan"} {
		index := &textPassIndex{existing: map[string]source.Text{"note.md": {Producer: producer}}}
		var reread []string
		cut := newCutter(Index{sources: index, queries: sourceQueries{lookup: index},
			readNote: func(_ context.Context, _ domain.Vault, path string) error {
				reread = append(reread, path)
				return nil
			},
		}, nil, nil)
		on := openVault{files: shelf, texts: textPassFiles{hash: "hash", liveErr: text.ErrNoText}}
		var res vaultreading.IndexResult
		err := cut.readSource(t.Context(), libraryfake.GetFirst(), on, "note.md", cut.sizes, &res)
		if err != nil || (len(reread) == 1) != (producer != "") || len(index.extractions) != 0 || res.Unreadable != 0 {
			t.Errorf("producer = %q, reread = %v, result = %+v, error = %v", producer, reread, res, err)
		}
	}
}

func TestTextPassSkipsRepeatedAndExcludedSourcesAcrossQueries(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("book.pdf", domain.KindFile, []byte("book"), 1)
	shelf.Put("skip.pdf", domain.KindFile, []byte("skip"), 1)
	index := &textPassIndex{}
	cut := newCutter(Index{sources: index}, nil, func(path string) bool { return path == "skip.pdf" })
	on := openVault{files: shelf, texts: textPassFiles{}}
	run := cutRun{tried: map[string]bool{}, sizes: cut.sizes, res: &vaultreading.IndexResult{}}
	for _, want := range []int{1, 0} {
		n, err := cut.cutNewPaths(t.Context(), libraryfake.GetFirst(), on, []string{"skip.pdf", "book.pdf", "book.pdf"}, run)
		if err != nil || n != want {
			t.Errorf("fresh paths = %d, error = %v, want %d", n, err, want)
		}
	}
	if len(index.extractions) != 1 || index.extractions[0].Source.FileStat.Path != "book.pdf" {
		t.Errorf("extractions = %v", index.extractions)
	}
}

func TestTextPassDistinguishesVanishingFilesFromUnreadableFiles(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("book.pdf", domain.KindFile, []byte("book"), 1)
	failure := errors.New("cannot read")
	for _, tc := range []struct {
		name       string
		hashErr    error
		liveErr    error
		vanished   int
		unreadable int
		writes     int
		reported   error
	}{
		{"vanished", edit.ErrNotExist, nil, 1, 0, 0, nil},
		{"hash failed", failure, nil, 0, 1, 0, nil},
		{"no live version", nil, text.ErrNoText, 0, 1, 1, nil},
		{"version failed", nil, failure, 0, 1, 1, failure},
	} {
		index := &textPassIndex{}
		var reported error
		cut := newCutter(Index{sources: index, errorHandler: func(err error) { reported = err }}, nil, nil)
		on := openVault{files: shelf, texts: textPassFiles{
			hasText: map[string]bool{"book.pdf": true}, hash: "hash", hashErr: tc.hashErr, liveErr: tc.liveErr,
		}}
		var res vaultreading.IndexResult
		err := cut.readSource(t.Context(), libraryfake.GetFirst(), on, "book.pdf", cut.sizes, &res)
		if err != nil || res.Vanished != tc.vanished || res.Unreadable != tc.unreadable ||
			len(index.extractions) != tc.writes || !errors.Is(reported, tc.reported) {
			t.Errorf("%s: result = %+v, writes = %v, reported = %v, error = %v", tc.name, res, index.extractions, reported, err)
		}
	}
}

func TestTextPassReportsProgressForNewChunks(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("book.pdf", domain.KindFile, []byte("book"), 1)
	index := &textPassIndex{}
	doc := domain.NewVersionText(domain.TextVersion{Path: "book.pdf", Key: "v1", PluginID: "reader"}, []domain.TextSegment{{Text: "A chapter about entropy."}})
	on := openVault{files: shelf, texts: textPassFiles{hasText: map[string]bool{"book.pdf": true}, doc: doc, hash: "hash"}}
	var reports []vaultreading.IndexResult
	cutter := newCutter(Index{sources: index}, func(res vaultreading.IndexResult) { reports = append(reports, res) }, nil)
	var res vaultreading.IndexResult
	err := cutter.readSource(t.Context(), libraryfake.GetFirst(), on, "book.pdf", cutter.sizes, &res)
	if err != nil || res.Extracted != 1 || res.Chunks < 1 || len(reports) != 2 || reports[0].CurrentSource != "book.pdf" || reports[1] != res {
		t.Errorf("progress = %v, result = %v, error = %v", reports, res, err)
	}
}

func TestTextPassStopsOnQueryAndWriteFailures(t *testing.T) {
	failure := errors.New("index unavailable")
	shelf := libraryfake.NewLibrary()
	shelf.Put("book.pdf", domain.KindFile, []byte("book"), 1)
	v := libraryfake.GetFirst()
	on := openVault{files: shelf, texts: textPassFiles{}}
	for _, index := range []*textPassIndex{
		{unchunkedErr: failure},
		{recipeErr: failure},
		{unchunked: []string{"book.pdf"}, saveErr: failure},
	} {
		cutter := newCutter(Index{sources: index, queries: sourceQueries{backlog: index}}, nil, nil)
		var res vaultreading.IndexResult
		if err := cutter.cut(t.Context(), v, on, nil, nil, &res); !errors.Is(err, failure) {
			t.Errorf("index = %+v, error = %v", index, err)
		}
	}
	index := &textPassIndex{saveErr: failure}
	cutter := newCutter(Index{sources: index}, nil, nil)
	for _, readErr := range []error{nil, text.ErrNoText, failure} {
		on.texts = textPassFiles{hasText: map[string]bool{"book.pdf": true}, liveErr: readErr}
		var res vaultreading.IndexResult
		if err := cutter.readSource(t.Context(), v, on, "book.pdf", cutter.sizes, &res); !errors.Is(err, failure) || res.Extracted != 0 {
			t.Errorf("write failure = %v, result = %v", err, res)
		}
	}
}

func TestTextPassReportsErrorsWhileRestoringNotes(t *testing.T) {
	failure := errors.New("cannot restore")
	v := libraryfake.GetFirst()
	index := &textPassIndex{readErr: failure}
	cutter := newCutter(Index{
		queries:  sourceQueries{lookup: index},
		readNote: func(context.Context, domain.Vault, string) error { return failure },
	}, nil, nil)
	if err := cutter.dropVersionOfNote(t.Context(), v, "a.md"); !errors.Is(err, failure) {
		t.Errorf("lookup error = %v", err)
	}
	index.readErr = nil
	if err := cutter.dropVersionOfNote(t.Context(), v, "a.md"); err != nil {
		t.Errorf("unindexed note returned %v", err)
	}
	index.existing = map[string]source.Text{"a.md": {Producer: "reader"}}
	if err := cutter.dropVersionOfNote(t.Context(), v, "a.md"); !errors.Is(err, failure) {
		t.Errorf("restoration error = %v", err)
	}
}

func TestTextPassQueriesNotesOnlyForRecognizedSources(t *testing.T) {
	v := libraryfake.GetFirst()
	index := &textPassIndex{}
	cutter := newCutter(Index{sources: index, queries: sourceQueries{backlog: index}}, nil, nil)
	var res vaultreading.IndexResult
	if err := cutter.cut(t.Context(), v, openVault{}, nil, nil, &res); err != nil || !slices.Equal(index.recipeQueries, []domain.SourceKind{domain.KindFile}) {
		t.Errorf("empty pass queried %v, error = %v", index.recipeQueries, err)
	}
	index.recipeQueries = nil
	stats := map[string]domain.FileStat{"a.md": {Path: "a.md"}}
	if err := cutter.cut(t.Context(), v, openVault{}, stats, nil, &res); err != nil || !slices.Equal(index.recipeQueries, []domain.SourceKind{domain.KindFile, domain.KindNote}) {
		t.Errorf("recognized notes queried %v, error = %v", index.recipeQueries, err)
	}
	index.recipeErr = errors.New("recipe lookup failed")
	if _, err := cutter.getNotePathsToCut(t.Context(), v, stats, nil, nil); !errors.Is(err, index.recipeErr) {
		t.Errorf("recipe lookup error = %v", err)
	}
}

func TestTextPassStopsOnCancellationBeforeReading(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cutter := newCutter(Index{}, nil, nil)
	run := cutRun{tried: map[string]bool{}, res: &vaultreading.IndexResult{}}
	if n, err := cutter.cutNewPaths(ctx, libraryfake.GetFirst(), openVault{}, []string{"book.pdf"}, run); !errors.Is(err, context.Canceled) || n != 1 {
		t.Errorf("attempts = %d, error = %v", n, err)
	}
}

func TestIndexReportsVaultAndCleanupErrors(t *testing.T) {
	v := libraryfake.GetFirst()
	shelf := libraryfake.NewLibrary()
	index := &textPassIndex{}
	failure := errors.New("cleanup failed")
	deps := IndexDeps{
		Readers: libraryfake.Vaults{v.ID: shelf}, Sources: index, Records: index, Backlog: index,
		DeleteLostTexts: func(context.Context, domain.Vault) error { return failure },
	}
	if _, err := NewIndex(deps).Execute(t.Context(), v); !errors.Is(err, failure) {
		t.Errorf("cleanup error = %v", err)
	}
	index.recognitionErr = failure
	if _, err := NewIndex(deps).Execute(t.Context(), v); !errors.Is(err, failure) {
		t.Errorf("recognition error = %v", err)
	}
	if _, err := NewIndex(deps).IndexOne(t.Context(), libraryfake.GetSecond(), "book.pdf"); err == nil {
		t.Error("reading an unknown vault succeeded")
	}
}
