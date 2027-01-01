package note

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

type undoStorage struct {
	entries    []history.Entry
	readErr    error
	openErr    error
	contentErr error
	writerErr  error
	writeErr   error
	writes     []string
}

func (s *undoStorage) ListChangeSetEntries(context.Context, domain.VaultID, string) ([]history.Entry, error) {
	return s.entries, s.readErr
}

func (s *undoStorage) Open(domain.Vault) (vaultport.VaultReader, error) {
	return checkedReader{}, s.openErr
}

func (s *undoStorage) ReadContent(context.Context, string) ([]byte, error) {
	return []byte("previous"), s.contentErr
}

func (s *undoStorage) OpenFileWriter(domain.Vault) (vaultport.FileWriter, error) {
	return s, s.writerErr
}

func (s *undoStorage) WriteFile(_ context.Context, path string, _ []byte, _ domain.FileStat) (vault.WriteResult, error) {
	s.writes = append(s.writes, path)
	return vault.WriteResult{}, s.writeErr
}

func (s *undoStorage) getDeps() UndoChangeSetDeps {
	return UndoChangeSetDeps{Entries: s, Readers: s, Contents: s, Writers: s, Now: testsupport.NewClock(), Entropy: testsupport.NewEntropy()}
}

func TestUndoStopsBeforeWritingWhenPreparationFails(t *testing.T) {
	failure := errors.New("storage unavailable")
	for _, tc := range []struct {
		name  string
		store *undoStorage
		run   string
		want  error
	}{
		{"missing change set", &undoStorage{}, "", history.ErrNoChangeSet},
		{"history failure", &undoStorage{readErr: failure}, "run", failure},
		{"vault failure", &undoStorage{openErr: failure}, "run", failure},
		{"missing entropy", &undoStorage{}, "run", ulid.ErrNoEntropy},
	} {
		deps := tc.store.getDeps()
		if errors.Is(tc.want, ulid.ErrNoEntropy) {
			deps.Entropy = nil
		}
		out, err := NewUndoChangeSet(deps).Execute(t.Context(), domain.Vault{ID: "v1"}, tc.run)
		if !errors.Is(err, tc.want) || len(out.Undone)+len(out.Kept)+len(tc.store.writes) != 0 {
			t.Errorf("%s: result = %+v, writes = %v, error = %v", tc.name, out, tc.store.writes, err)
		}
	}
}

func TestUndoDistinguishesConflictsFromStorageFailures(t *testing.T) {
	failure := errors.New("disk failed")
	for _, tc := range []struct {
		name  string
		store *undoStorage
		want  error
	}{
		{"missing content", &undoStorage{contentErr: history.ErrContentNotKept}, nil},
		{"changed during undo", &undoStorage{writeErr: edit.ErrStale}, nil},
		{"path occupied", &undoStorage{writeErr: vault.ErrAlreadyExists}, nil},
		{"file removed", &undoStorage{writeErr: edit.ErrNotExist}, nil},
		{"content failure", &undoStorage{contentErr: failure}, failure},
		{"writer failure", &undoStorage{writerErr: failure}, failure},
		{"write failure", &undoStorage{writeErr: failure}, failure},
	} {
		tc.store.entries = []history.Entry{
			{Kind: history.KindWrite, Path: "a.md", HashBefore: "original", HashAfter: domain.HashContent([]byte("content"))},
		}
		result, err := NewUndoChangeSet(tc.store.getDeps()).Execute(t.Context(), domain.Vault{ID: "v1"}, "run")
		if !errors.Is(err, tc.want) || len(result.Undone) != 0 || (tc.want == nil && !slices.Equal(result.Kept, []string{"a.md"})) {
			t.Errorf("%s: result = %+v, error = %v", tc.name, result, err)
		}
	}
}

func TestUndoPreservesPartialResultsAndReportsEachPathOnce(t *testing.T) {
	failure := errors.New("writer unavailable")
	hash := domain.HashContent([]byte("content"))
	store := &undoStorage{writerErr: failure, entries: []history.Entry{
		{Kind: history.KindWrite, Path: "failure.md", HashAfter: hash, HashBefore: "old"},
		{Kind: history.KindWrite, Path: "second.md", HashAfter: "changed"},
		{Kind: history.KindWrite, Path: "first.md", HashAfter: hash},
		{Kind: history.KindWrite, Path: "first.md", HashAfter: "changed"},
	}}
	out, err := NewUndoChangeSet(store.getDeps()).Execute(t.Context(), domain.Vault{ID: "v1"}, "run")
	if !errors.Is(err, failure) || !slices.Equal(out.Kept, []string{"first.md", "second.md"}) || len(out.Undone) != 0 {
		t.Errorf("result = %+v, error = %v", out, err)
	}
}

func TestUndoChecksFolderIdentityAndPropagatesReadErrors(t *testing.T) {
	failure := errors.New("read failed")
	hash := domain.HashContent([]byte("content"))
	for _, tc := range []struct {
		name   string
		reader checkedReader
		hash   string
		match  bool
		want   error
	}{
		{"folder", checkedReader{folders: map[string][]domain.Entry{"a": nil}}, "", true, nil},
		{"missing folder", checkedReader{}, "", false, nil},
		{"folder replacing file", checkedReader{folders: map[string][]domain.Entry{"a": nil}}, hash, false, nil},
		{"missing file", checkedReader{openErr: edit.ErrNotExist}, hash, false, nil},
		{"ignored file", checkedReader{openErr: edit.ErrNotANote}, hash, false, nil},
		{"read failure", checkedReader{openErr: failure}, hash, false, failure},
		{"close failure", checkedReader{closeErr: failure}, hash, false, failure},
	} {
		match, err := isAsTheChangeSetLeft(t.Context(), tc.reader, history.Entry{Path: "a", HashAfter: tc.hash})
		if match != tc.match || !errors.Is(err, tc.want) {
			t.Errorf("%s: match = %v, error = %v", tc.name, match, err)
		}
	}
}
