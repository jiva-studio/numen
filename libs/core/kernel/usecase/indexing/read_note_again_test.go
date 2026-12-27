package indexing_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// readOnce is a refresh that answers every read with the paths it could not read and an error.
type readOnce struct {
	unreadable []string
	err        error
	requested  []string
}

func (r *readOnce) Execute(_ context.Context, _ domain.Vault, paths []string) (indexing.RefreshResult, error) {
	r.requested = paths
	return indexing.RefreshResult{Unreadable: r.unreadable}, r.err
}

func TestReadNoteAgainReturnsAnErrorForAnUnreadableNote(t *testing.T) {
	t.Parallel()
	read := indexing.NewReadNoteAgain(&readOnce{unreadable: []string{"notes/a.md"}})

	if err := read.Execute(t.Context(), domain.Vault{}, "notes/a.md"); !errors.Is(err, indexing.ErrNoteUnreadable) {
		t.Fatalf("error is %v, want ErrNoteUnreadable", err)
	}
}

func TestReadNoteAgainReturnsTheRefreshError(t *testing.T) {
	t.Parallel()
	failure := errors.New("index closed")
	read := indexing.NewReadNoteAgain(&readOnce{err: failure})

	if err := read.Execute(t.Context(), domain.Vault{}, "notes/a.md"); !errors.Is(err, failure) {
		t.Fatalf("error is %v, want the refresh error", err)
	}
}

func TestReadNoteAgainReturnsNilForAnIndexedNote(t *testing.T) {
	t.Parallel()
	refresh := &readOnce{}
	read := indexing.NewReadNoteAgain(refresh)

	if err := read.Execute(t.Context(), domain.Vault{}, "notes/a.md"); err != nil || len(refresh.requested) != 1 || refresh.requested[0] != "notes/a.md" {
		t.Fatalf("error is %v for %v", err, refresh.requested)
	}
}
