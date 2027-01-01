package indexing_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"

	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
)

// A scan cuts the notes at the chunk size the embedding plugin reports. These tests are about when it
// reads a note whose file did not change: when the recorded cut is not the cut it makes now.

func newOrchardVault(t *testing.T) domain.Vault {
	t.Helper()
	return vaulttest.NewVault(t, map[string]string{
		"Hedge.md":   "# Hedge\n\nThe hedge along the lane is thick and tangled.\n",
		"Gate.md":    "# Gate\n\nThe gate of the orchard sticks in wet weather.\n",
		"Compost.md": "# Compost\n\nThe compost heap sits behind the shed.\n",
	})
}

func scanAt(db *scanIndex, tokens int) indexing.Scan {
	return scanAtBacklog(db, tokens, db.Chunks().Sources())
}

func scanAtBacklog(db *scanIndex, tokens int, backlog indexing.ScanSources) indexing.Scan {
	scan := indexing.NewScan(vaultreader.Readers{}, db.Vaults().Repository(), db.Notes().Repository(), db.Notes().Queries(), db.Maintenance(), backlog)
	scan.Walks = &db.walks
	scan.Cut = chunking.NewCutNotes(tokens)
	scan.ShouldRecut = tokens > 0
	return scan
}

// forbiddenBacklog fails the test when it is asked which sources were cut by another recipe.
type forbiddenBacklog struct {
	indexing.ScanSources
	t *testing.T
}

func (b forbiddenBacklog) GetSourcesWithOtherRecipe(context.Context, domain.VaultID, domain.SourceKind, []string, int) ([]string, error) {
	b.t.Error("a scan that does not know the chunk size asked for the paths to cut again")
	return nil, nil
}

// emptyBacklog names no note cut by another recipe.
type emptyBacklog struct {
	indexing.ScanSources
}

func (emptyBacklog) GetSourcesWithOtherRecipe(context.Context, domain.VaultID, domain.SourceKind, []string, int) ([]string, error) {
	return nil, nil
}

func getNotesWithOtherChunking(t *testing.T, db *scanIndex, v domain.Vault, tokens int) []string {
	t.Helper()
	paths, err := db.Chunks().Sources().GetSourcesWithOtherRecipe(t.Context(), v.ID, domain.KindNote, []string{chunking.NewCutNotes(tokens).Recipe()}, 100)
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func runScan(t *testing.T, scan indexing.Scan, v domain.Vault) vaultreading.ScanResult {
	t.Helper()
	res, err := scan.Execute(t.Context(), v)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestScanRecutsNotesOfThePreviousRecipeAndKeepsTheirByteRanges(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	const prefix = "---\ntitle: Архив\n---\n  "
	notes := map[string]string{
		"year.md": "1986",
		"id.md":   "93800124",
		"code.md": "x:=f(42);",
	}
	files := make(map[string]string, len(notes))
	for path, body := range notes {
		files[path] = prefix + body + "\n"
	}
	v, db := vaulttest.NewVault(t, files), openIndex(t)
	scan := scanAt(db, 512)
	runScan(t, scan, v)
	reader, err := (vaultreader.Readers{}).Open(v)
	if err != nil {
		t.Fatal(err)
	}
	previous := scan.Cut
	previous.Legibility = chunking.Legibility{Alphabetic: chunking.DefaultAlphabetic, Dirty: chunking.DefaultDirty}
	for path, raw := range files {
		ref, err := reader.StatFile(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		old := previous.Execute([]domain.Note{markdown.Parse(ref, []byte(raw))})
		old[0].Recipe = "note-cut-1/large=-1+40/small=50+10/limit=1024"
		if err := db.Notes().Repository().Save(ctx, v.ID, old); err != nil {
			t.Fatal(err)
		}
		if got := searchNotes(t, db, v, notes[path]); len(got) != 0 {
			t.Fatalf("old index already found %q in %v", notes[path], got)
		}
	}
	if res := runScan(t, scan, v); res.Indexed != len(notes) {
		t.Fatalf("recut %d notes, want %d", res.Indexed, len(notes))
	}
	if res := runScan(t, scan, v); res.Indexed != 0 || res.Unchanged != len(notes) {
		t.Fatalf("second scan: %+v", res)
	}
	for path, body := range notes {
		found, err := db.Chunks().Search().FindLexical(ctx, v.ID, source.LexicalQuery{Text: body, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != 1 || found[0].Path != path || found[0].Start != len(prefix) || found[0].Length != len(body) {
			t.Errorf("search for %q returned %+v, want %s at byte %d for %d bytes", body, found, path, len(prefix), len(body))
		}
	}
}

func TestAScanChunksEveryNoteOfAnotherChunkSizeAndNoNoteOnTheNextScan(t *testing.T) {
	t.Parallel()
	v, db := newOrchardVault(t), openIndex(t)

	if res := runScan(t, scanAt(db, 256), v); res.Indexed != 3 {
		t.Fatalf("first scan indexed %d notes, want 3", res.Indexed)
	}
	res := runScan(t, scanAt(db, 512), v)
	if res.Indexed != 3 || res.Unchanged != 0 {
		t.Errorf("scan at another size: indexed %d, unchanged %d; want 3 and 0", res.Indexed, res.Unchanged)
	}
	if got := getNotesWithOtherChunking(t, db, v, 512); len(got) != 0 {
		t.Errorf("%v were not cut at 512 tokens after the scan", got)
	}
	res = runScan(t, scanAt(db, 512), v)
	if res.Indexed != 0 || res.Unchanged != 3 {
		t.Errorf("second scan at the same size: indexed %d, unchanged %d; want 0 and 3", res.Indexed, res.Unchanged)
	}
}

func TestAScanAtTheRecordedChunkSizeReadsNoNote(t *testing.T) {
	t.Parallel()
	v, db := newOrchardVault(t), openIndex(t)
	runScan(t, scanAt(db, 512), v)

	if res := runScan(t, scanAt(db, 512), v); res.Indexed != 0 || res.Unchanged != 3 {
		t.Errorf("indexed %d, unchanged %d; want 0 and 3", res.Indexed, res.Unchanged)
	}
}

func TestAScanWithNoCheckGivenReadsNoUnchangedNoteWhateverItsSize(t *testing.T) {
	t.Parallel()
	v, db := newOrchardVault(t), openIndex(t)
	runScan(t, scanAt(db, 256), v)

	scan := scanAtBacklog(db, 512, emptyBacklog{ScanSources: db.Chunks().Sources()})
	if res := runScan(t, scan, v); res.Indexed != 0 || res.Unchanged != 3 {
		t.Errorf("indexed %d, unchanged %d; want 0 and 3", res.Indexed, res.Unchanged)
	}
}

func TestAScanWithoutAChunkSizeNeitherAsksForRecutPathsNorReadsAnyNote(t *testing.T) {
	t.Parallel()
	v, db := newOrchardVault(t), openIndex(t)
	runScan(t, scanAt(db, 512), v)

	scan := scanAtBacklog(db, 0, forbiddenBacklog{ScanSources: db.Chunks().Sources(), t: t})
	if res := runScan(t, scan, v); res.Indexed != 0 || res.Unchanged != 3 {
		t.Errorf("indexed %d, unchanged %d; want 0 and 3", res.Indexed, res.Unchanged)
	}
}

func TestANoteChangedWithoutAKnownSizeUsesTheDefaultAndALaterSizeRechunksOnlyTheOthers(t *testing.T) {
	t.Parallel()
	v, db := newOrchardVault(t), openIndex(t)
	runScan(t, scanAt(db, 512), v)

	changed := filepath.Join(v.Path, "Gate.md")
	if err := os.WriteFile(changed, []byte("# Gate\n\nThe gate of the orchard was mended in spring.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Date(2040, time.January, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(changed, later, later); err != nil {
		t.Fatal(err)
	}

	if res := runScan(t, scanAt(db, 0), v); res.Indexed != 1 || res.Unchanged != 2 {
		t.Errorf("scan with an unknown size: indexed %d, unchanged %d; want 1 and 2", res.Indexed, res.Unchanged)
	}
	if got := getNotesWithOtherChunking(t, db, v, 0); !slices.Equal(got, []string{"Compost.md", "Hedge.md"}) {
		t.Errorf("notes not cut at the default = %v, want the two left alone", got)
	}

	if res := runScan(t, scanAt(db, 512), v); res.Indexed != 1 || res.Unchanged != 2 {
		t.Errorf("scan at 512: indexed %d, unchanged %d; want only the note cut at the default", res.Indexed, res.Unchanged)
	}
	if res := runScan(t, scanAt(db, 256), v); res.Indexed != 3 {
		t.Errorf("scan at 256: indexed %d, want all 3", res.Indexed)
	}
}

// recipeless saves notes without the recipe of their cut, as an index made before notes kept one.
type recipeless struct{ noteport.NoteRepository }

func (r recipeless) Save(ctx context.Context, v domain.VaultID, notes []domain.NoteChunks) error {
	for i := range notes {
		notes[i].Recipe = ""
	}
	return r.NoteRepository.Save(ctx, v, notes)
}

func TestNotesWithoutARecordedChunkingAreChunkedOnceWhenTheSizeIsKnown(t *testing.T) {
	t.Parallel()
	v, db := newOrchardVault(t), openIndex(t)
	old := indexing.NewScan(vaultreader.Readers{}, db.Vaults().Repository(), recipeless{db.Notes().Repository()}, db.Notes().Queries(), db.Maintenance(), db.Chunks().Sources())
	old.Walks = &db.walks
	old.Cut = chunking.NewCutNotes(512)
	runScan(t, old, v)
	if got := getNotesWithOtherChunking(t, db, v, 512); len(got) != 3 {
		t.Fatalf("%d notes have a recorded cut, want none", 3-len(got))
	}

	if res := runScan(t, scanAt(db, 512), v); res.Indexed != 3 {
		t.Errorf("first scan with a known size indexed %d notes, want 3", res.Indexed)
	}
	if res := runScan(t, scanAt(db, 512), v); res.Indexed != 0 {
		t.Errorf("next scan indexed %d notes, want none", res.Indexed)
	}
	if got := getNotesWithOtherChunking(t, db, v, 512); len(got) != 0 {
		t.Errorf("%v still have no recorded cut", got)
	}
}

func TestRechunkedNotesAreCountedAndSavedInGroupsLikeChangedFiles(t *testing.T) {
	t.Parallel()
	const notes = 600
	v, db := vaulttest.GenerateVault(t, notes), openIndex(t)
	runScan(t, scanAt(db, 256), v)

	content := &groupedWrites{}
	scan := indexing.NewScan(vaultreader.Readers{}, db.Vaults().Repository(), content, db.Notes().Queries(), db.Maintenance(), db.Chunks().Sources())
	scan.Walks = &db.walks
	scan.Cut = chunking.NewCutNotes(512)
	scan.ShouldRecut = true
	res := runScan(t, scan, v)

	if res.Indexed != notes || len(content.groups) != 2 {
		t.Errorf("indexed %d notes in %d groups, want %d in 2", res.Indexed, len(content.groups), notes)
	}
	for _, group := range content.groups {
		if len(group) > 500 {
			t.Errorf("a group of %d notes", len(group))
		}
	}
}
