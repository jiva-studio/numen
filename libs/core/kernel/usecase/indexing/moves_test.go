package indexing

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

type moveIndex struct {
	RemovalLookup
	sourceport.SourceRepository
	keys    []source.FileKey
	lookups int
	moves   []source.Move
	readErr error
	moveErr error
	paths   []string
}

func (i *moveIndex) GetMoveKeys(_ context.Context, _ domain.VaultID, paths []string) ([]source.FileKey, error) {
	i.lookups++
	i.paths = slices.Clone(paths)
	return i.keys, i.readErr
}

func (i *moveIndex) MoveSources(_ context.Context, _ domain.VaultID, from, to string) error {
	i.moves = append(i.moves, source.Move{From: from, To: to})
	return i.moveErr
}

func TestRefreshRejectsAlreadyIndexedDestinations(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("existing.pdf", domain.KindFile, []byte("book"), 1)
	index := &moveIndex{keys: []source.FileKey{{Path: "existing.pdf", Kind: domain.KindFile, Size: 4}}}
	refresh := Refresh{queries: index, sources: index}
	edited, err := refresh.followMoves(t.Context(), libraryfake.GetFirst(), shelf, []string{"old.pdf", "existing.pdf"}, nil)
	if err != nil || len(edited) != 0 || len(index.moves) != 0 || len(shelf.Reads) != 0 {
		t.Errorf("edited = %v, moves = %v, reads = %v, error = %v", edited, index.moves, shelf.Reads, err)
	}
}

func TestMoveFollowerReadsOnlyFilesThatCanMatch(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("new.pdf", domain.KindFile, []byte("book"), 1)
	shelf.Put("other.pdf", domain.KindFile, []byte("longer"), 1)
	shelf.Put("note.md", domain.KindNote, []byte("book"), 1)
	shelf.Put("unreadable.pdf", domain.KindFile, []byte("more"), 1)
	hash := domain.HashContent([]byte("book"))
	index := &moveIndex{keys: []source.FileKey{{Path: "old.pdf", Kind: domain.KindFile, Size: 4, Hash: hash}}}
	follower := moveFollower{keys: index, mover: index, reader: shelf}
	added := []domain.FileStat{
		{Path: "new.pdf", Kind: domain.KindFile, Size: 4},
		{Path: "other.pdf", Kind: domain.KindFile, Size: 6},
		{Path: "note.md", Kind: domain.KindNote, Size: 4},
		{Path: "unreadable.pdf", Kind: domain.KindFile, Size: 4, Hash: domain.HashContent([]byte("more"))},
	}
	moves, err := follower.follow(t.Context(), libraryfake.GetFirst(), []string{"old.pdf"}, added)
	want := []source.Move{{From: "old.pdf", To: "new.pdf"}}
	if err != nil || !slices.Equal(moves, want) || !slices.Equal(index.moves, want) {
		t.Errorf("moves = %v, applied = %v, error = %v", moves, index.moves, err)
	}
	if len(shelf.Reads) != 1 || shelf.Reads["new.pdf"] != 1 {
		t.Errorf("reads = %v, want just new.pdf", shelf.Reads)
	}
}

func TestMoveFollowerSkipsTheIndexWithoutBothSidesOfAMove(t *testing.T) {
	index := &moveIndex{}
	follower := moveFollower{keys: index, mover: index}
	v := libraryfake.GetFirst()
	for _, tc := range []struct {
		gone  []string
		added []domain.FileStat
	}{
		{gone: []string{"old.pdf"}},
		{added: []domain.FileStat{{Path: "new.pdf"}}},
	} {
		moves, err := follower.follow(t.Context(), v, tc.gone, tc.added)
		if err != nil || len(moves) != 0 || index.lookups != 0 {
			t.Errorf("moves = %v, error = %v, lookups = %d", moves, err, index.lookups)
		}
	}
}

func TestMoveFollowerStopsOnIndexFailureOrCancellation(t *testing.T) {
	failure := errors.New("index unavailable")
	hash := domain.HashContent([]byte("book"))
	key := source.FileKey{Path: "old.pdf", Kind: domain.KindFile, Hash: hash, Size: 4}
	added := []domain.FileStat{{Path: "new.pdf", Kind: domain.KindFile, Hash: hash, Size: 4}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		ctx   context.Context
		index *moveIndex
		want  error
		calls int
	}{
		{t.Context(), &moveIndex{readErr: failure}, failure, 0},
		{t.Context(), &moveIndex{keys: []source.FileKey{key}, moveErr: failure}, failure, 1},
		{ctx, &moveIndex{keys: []source.FileKey{key}}, context.Canceled, 0},
	} {
		follower := moveFollower{keys: tc.index, mover: tc.index}
		moves, err := follower.follow(tc.ctx, libraryfake.GetFirst(), []string{key.Path}, added)
		if !errors.Is(err, tc.want) || len(moves) != 0 || len(tc.index.moves) != tc.calls {
			t.Errorf("moves = %v, attempts = %v, error = %v", moves, tc.index.moves, err)
		}
	}
}

func TestMoveFollowerDoesNotPairAnUnreadableFile(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	for _, kind := range []domain.SourceKind{domain.KindFile, domain.KindNote} {
		shelf.PutAbsent("new", kind, 4, 1)
		index := &moveIndex{keys: []source.FileKey{{Path: "old", Kind: kind, Size: 4, Hash: domain.HashContent([]byte("book"))}}}
		follower := moveFollower{keys: index, mover: index, reader: shelf}
		moves, err := follower.follow(t.Context(), libraryfake.GetFirst(), []string{"old"}, []domain.FileStat{{Path: "new", Kind: kind, Size: 4}})
		if err != nil || len(moves) != 0 || len(index.moves) != 0 {
			t.Errorf("%s: moves = %v, applied = %v, error = %v", kind, moves, index.moves, err)
		}
	}
}

func TestMoveFollowerSkipsFilesWithoutRecordedKeys(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	index := &moveIndex{}
	follower := moveFollower{keys: index, mover: index}
	moves, err := follower.follow(ctx, libraryfake.GetFirst(), []string{"old.pdf"}, []domain.FileStat{{Path: "new.pdf"}})
	if err != nil || len(moves) != 0 || index.lookups != 1 {
		t.Errorf("moves = %v, error = %v, lookups = %d", moves, err, index.lookups)
	}
}

func TestRefreshExcludesIndexedPathsFromMoveCandidates(t *testing.T) {
	index := &moveIndex{keys: []source.FileKey{{Path: "existing.pdf"}}}
	refresh := Refresh{queries: index}
	present := []domain.FileStat{{Path: "existing.pdf"}, {Path: "new.pdf"}}
	added, err := refresh.getUnindexedFiles(t.Context(), libraryfake.GetFirst(), present)
	if err != nil || !slices.Equal(index.paths, []string{"existing.pdf", "new.pdf"}) || len(added) != 1 || added[0].Path != "new.pdf" {
		t.Errorf("lookups = %v, added = %v, error = %v", index.paths, added, err)
	}
	index.readErr = errors.New("lookup failed")
	if _, err := refresh.getUnindexedFiles(t.Context(), libraryfake.GetFirst(), present); !errors.Is(err, index.readErr) {
		t.Errorf("lookup error = %v", err)
	}
}

type closeFailure struct {
	io.ReadSeekCloser
	err error
}

func (f closeFailure) Close() error {
	return errors.Join(f.ReadSeekCloser.Close(), f.err)
}

type fileReader struct {
	vaultport.VaultReader
	err error
}

func (r fileReader) Open(ctx context.Context, path string) (io.ReadSeekCloser, error) {
	file, err := r.VaultReader.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	return closeFailure{ReadSeekCloser: file, err: r.err}, nil
}

func TestHashStreamReportsOpenAndCloseFailures(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("book.pdf", domain.KindFile, []byte("book"), 1)
	failure := errors.New("close failed")
	reader := fileReader{VaultReader: shelf, err: failure}
	if _, err := hashStream(t.Context(), reader, "book.pdf"); !errors.Is(err, failure) {
		t.Errorf("close error = %v", err)
	}
	if _, err := hashStream(t.Context(), shelf, "missing.pdf"); err == nil {
		t.Error("missing file produced no error")
	}
	key := source.FileKey{Path: "book.pdf", Kind: domain.KindFile}
	if got := (moveFollower{reader: reader}).readKey(t.Context(), key); got != key {
		t.Errorf("failed file read changed the key to %v", got)
	}
}

func TestMoveCandidatesExcludeAssetsAndAbsentNotes(t *testing.T) {
	indexed := map[string]domain.FileStat{"z.md": {}, "a.md": {}, "present.md": {}}
	found := []domain.FileStat{
		{Path: "asset.pdf", Kind: domain.KindFile},
		{Path: "absent.md", Kind: domain.KindNote, IsAbsent: true},
		{Path: "present.md", Kind: domain.KindNote},
		{Path: "new.md", Kind: domain.KindNote},
	}
	gone, added := getMoveCandidates(indexed, found)
	if !slices.Equal(gone, []string{"a.md", "z.md"}) || len(added) != 1 || added[0].Path != "new.md" {
		t.Errorf("gone = %v, added = %v", gone, added)
	}
}

func TestMergePathsSortsAndDeduplicatesRetries(t *testing.T) {
	if got := mergePaths([]string{"z.md", "b.md"}, []string{"a.md", "b.md"}); !slices.Equal(got, []string{"a.md", "b.md", "z.md"}) {
		t.Errorf("retry paths = %v", got)
	}
	if got := mergePaths(nil, []string{"z.md", "a.md"}); !slices.Equal(got, []string{"z.md", "a.md"}) {
		t.Errorf("first paths = %v", got)
	}
}

type directoryReader struct {
	vaultport.VaultReader
	folders []string
	err     error
}

func (r *directoryReader) List(_ context.Context, folder string) ([]domain.Entry, error) {
	r.folders = append(r.folders, folder)
	return []domain.Entry{{Path: "a/New.md"}, {Path: "b/NEW.md"}}, r.err
}

func TestCaseRenamesListOnlyFoldersWithDistinctSpellings(t *testing.T) {
	reader := &directoryReader{}
	paths := []string{"a/New.md", "a/new.md", "b/new.md", "b/NEW.md", "single.md", "single.md"}
	got, err := findCaseRenamed(t.Context(), reader, paths)
	slices.Sort(reader.folders)
	if err != nil || len(got) != 2 || !got["a/new.md"] || !got["b/new.md"] || !slices.Equal(reader.folders, []string{"a", "b"}) {
		t.Errorf("renames = %v, folders = %v, error = %v", got, reader.folders, err)
	}
	reader.err = errors.New("list failed")
	if _, err := findCaseRenamed(t.Context(), reader, paths); !errors.Is(err, reader.err) {
		t.Errorf("list error = %v", err)
	}
}

func TestScanTransfersTheRecipeCheckToTheNewPath(t *testing.T) {
	index := &moveIndex{keys: []source.FileKey{{Path: "old.md", Kind: domain.KindNote, Size: 4, Hash: "same"}}}
	scan := Scan{indexedVal: index, sources: index}
	v := libraryfake.GetFirst()
	walk := vaultWalk{
		recognized: map[string]domain.FileStat{"old.md": {Path: "old.md", Kind: domain.KindNote}},
		found:      []domain.FileStat{{Path: "new.md", Kind: domain.KindNote, Size: 4, Hash: "same"}},
		recutPaths: map[string]bool{"old.md": true},
	}
	if err := scan.followMoves(t.Context(), v, &walk); err != nil {
		t.Fatal(err)
	}
	if len(walk.recognized) != 1 || walk.recognized["new.md"].Path != "new.md" || !walk.recutPaths["new.md"] {
		t.Errorf("recognized = %v, recipes = %v", walk.recognized, walk.recutPaths)
	}
	index.readErr = errors.New("recipe lookup failed")
	if _, err := scan.getRecutPaths(t.Context(), v); !errors.Is(err, index.readErr) {
		t.Errorf("recipe lookup error = %v", err)
	}
	scan.ShouldRebuildIndex = true
	if paths, err := scan.getRecutPaths(t.Context(), v); err != nil || len(paths) != 0 {
		t.Errorf("recipe lookup on rebuild = %v, %v", paths, err)
	}
}

func (i *moveIndex) GetFileStats(context.Context, domain.VaultID) (map[string]domain.FileStat, error) {
	return nil, i.readErr
}

func (i *moveIndex) GetUnchunkedSources(context.Context, domain.VaultID, domain.SourceKind, int) ([]string, error) {
	return nil, i.readErr
}

func (i *moveIndex) GetSourcesWithOtherRecipe(context.Context, domain.VaultID, domain.SourceKind, []string, int) ([]string, error) {
	return nil, i.readErr
}
