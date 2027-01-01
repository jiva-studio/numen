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
	existing    map[string]source.Text
	recognized  []source.Text
	stats       map[string]domain.FileStat
	saved       []domain.Source
	extractions []domain.SourceChunks
	removed     []string
	other       []string
	readErr     error
	saveErr     error
}

func (i *textPassIndex) GetFileStats(context.Context, domain.VaultID, domain.SourceKind) (map[string]domain.FileStat, error) {
	return i.stats, i.readErr
}

func (i *textPassIndex) GetRecognizedSources(context.Context, domain.VaultID, domain.SourceKind) ([]source.Text, error) {
	return i.recognized, i.readErr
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

func (i *textPassIndex) GetSourcesWithOtherRecipe(context.Context, domain.VaultID, domain.SourceKind, []string, int) ([]string, error) {
	return i.other, i.readErr
}

type textPassFiles struct {
	textport.VaultTexts
	hasText  map[string]bool
	hash     string
	hashErr  error
	liveErr  error
	checkErr error
}

func (f textPassFiles) IsTextSource(_ context.Context, path string) (bool, error) {
	return f.hasText[path], f.checkErr
}

func (f textPassFiles) GetContentHash(context.Context, string) (string, error) {
	return f.hash, f.hashErr
}

func (f textPassFiles) GetLiveText(context.Context, string, string) (domain.VersionText, error) {
	return domain.VersionText{}, f.liveErr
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
	for _, index := range []*textPassIndex{{readErr: failure}, {saveErr: failure}} {
		index.stats = map[string]domain.FileStat{"old.pdf": {Path: "old.pdf", Kind: domain.KindFile}}
		var res vaultreading.IndexResult
		_, _, err := (discoverer{records: index, sources: index}).discover(t.Context(), libraryfake.GetFirst(), openVault{files: shelf}, &res)
		if !errors.Is(err, failure) || len(index.removed) != 0 || res.Recorded != 0 {
			t.Errorf("result = %+v, removed = %v, error = %v", res, index.removed, err)
		}
	}
}

func TestDiscoveryKeepsOnlyRecognizedNotesAndCutsOnlyTheirOldRecipes(t *testing.T) {
	index := &textPassIndex{
		recognized: []source.Text{{FileStat: domain.FileStat{Path: "known.md"}}, {FileStat: domain.FileStat{Path: "gone.md"}}},
		stats: map[string]domain.FileStat{"known.md": {Path: "known.md"}, "plain.md": {Path: "plain.md"}},
		other: []string{"known.md", "plain.md", "gone.md"},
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

func TestCuttingRereadsOnlyNotesWhoseVersionWasIndexed(t *testing.T) {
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

func TestCuttingSkipsRepeatedAndExcludedSourcesAcrossQueries(t *testing.T) {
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

func TestCuttingDistinguishesVanishingFilesFromUnreadableFiles(t *testing.T) {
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
