package indexing

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
)

type moveIndex struct {
	RemovalLookup
	sourceport.SourceRepository
	keys    []source.FileKey
	lookups int
	moves   []source.Move
	readErr error
	moveErr error
}

func (i *moveIndex) GetMoveKeys(context.Context, domain.VaultID, []string) ([]source.FileKey, error) {
	i.lookups++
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
