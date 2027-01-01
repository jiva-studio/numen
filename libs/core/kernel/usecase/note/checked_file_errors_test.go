package note

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

type checkedReader struct {
	vaultport.VaultReader
	statErr  error
	openErr  error
	closeErr error
	walkErr  error
	listErr  error
	paths    []string
	folders  map[string][]domain.Entry
}

func (r checkedReader) StatFile(context.Context, string) (domain.FileStat, error) {
	return domain.FileStat{}, r.statErr
}

func (r checkedReader) WalkFiles(_ context.Context, report func(domain.FileStat) error) error {
	for _, path := range r.paths {
		if err := report(domain.FileStat{Path: path}); err != nil {
			return err
		}
	}
	return r.walkErr
}

func (r checkedReader) List(_ context.Context, path string) ([]domain.Entry, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	entries, ok := r.folders[path]
	if !ok {
		return nil, edit.ErrNotExist
	}
	return entries, nil
}

type checkedStream struct {
	*bytes.Reader
	err error
}

func (s checkedStream) Close() error { return s.err }

func (r checkedReader) Open(context.Context, string) (io.ReadSeekCloser, error) {
	if r.openErr != nil {
		return nil, r.openErr
	}
	return checkedStream{Reader: bytes.NewReader([]byte("content")), err: r.closeErr}, nil
}

func TestCheckedMoveValidatesTheBaselineThroughTheEntireRead(t *testing.T) {
	failure := errors.New("read failed")
	baseline := &domain.FileStat{Path: "a.md", Hash: domain.HashContent([]byte("content"))}
	for _, tc := range []struct {
		name   string
		reader checkedReader
		want   error
		count  int
	}{
		{"matching content", checkedReader{}, nil, 1},
		{"missing before stat", checkedReader{statErr: edit.ErrNotExist}, edit.ErrNotExist, 0},
		{"missing after stat", checkedReader{openErr: edit.ErrNotExist}, edit.ErrStale, 0},
		{"stat failure", checkedReader{statErr: failure}, failure, 0},
		{"open failure", checkedReader{openErr: failure}, failure, 0},
		{"close failure", checkedReader{closeErr: failure}, failure, 0},
	} {
		n, err := countMatchingFiles(t.Context(), tc.reader, baseline.Path, baseline)
		if n != tc.count || !errors.Is(err, tc.want) {
			t.Errorf("%s: count = %d, error = %v, want %d and %v", tc.name, n, err, tc.count, tc.want)
		}
	}
}

func TestCheckedFolderCountsOnlyDescendantsAndPropagatesWalkErrors(t *testing.T) {
	reader := checkedReader{statErr: edit.ErrNotANote, paths: []string{"books/a.md", "books/sub/b.md", "bookshelf/a.md"}}
	n, err := countFiles(t.Context(), reader, "books/", true)
	if err != nil || n != 2 {
		t.Errorf("count = %d, error = %v", n, err)
	}
	if n, err := countFiles(t.Context(), reader, "books", false); n != 0 || !errors.Is(err, edit.ErrNotANote) {
		t.Errorf("file only: count = %d, error = %v", n, err)
	}
	reader.walkErr = errors.New("walk failed")
	if n, err := countFiles(t.Context(), reader, "books", true); n != 0 || !errors.Is(err, reader.walkErr) {
		t.Errorf("failed walk: count = %d, error = %v", n, err)
	}
}

func TestEmptyFolderRequiresEachExactDirectoryEntry(t *testing.T) {
	reader := checkedReader{
		statErr: edit.ErrNotANote,
		folders: map[string][]domain.Entry{
			"":            {{Name: "books", IsFolder: true}},
			"books":       {{Name: "empty", IsFolder: true}},
			"books/empty": nil,
		},
	}
	if n, err := countFiles(t.Context(), reader, "books/empty", true); n != 0 || err != nil {
		t.Errorf("empty folder: count = %d, error = %v", n, err)
	}
	for _, entry := range []domain.Entry{{Name: "other", IsFolder: true}, {Name: "books"}} {
		reader.folders[""] = []domain.Entry{entry}
		if _, err := countFiles(t.Context(), reader, "books/empty", true); !errors.Is(err, edit.ErrNotANote) {
			t.Errorf("root entry = %+v, error = %v", entry, err)
		}
	}
	reader.listErr = errors.New("list failed")
	if _, err := countFiles(t.Context(), reader, "books/empty", true); !errors.Is(err, reader.listErr) {
		t.Errorf("failed list: %v", err)
	}
}

func TestDestinationBaselineRequiresADistinctPathAndHash(t *testing.T) {
	for _, tc := range []struct {
		baseline *domain.FileStat
		want     bool
	}{
		{nil, false},
		{&domain.FileStat{Path: "Café.md"}, false},
		{&domain.FileStat{Path: "old.md", Hash: "h"}, false},
		{&domain.FileStat{Path: "different.md", Hash: "h"}, false},
		{&domain.FileStat{Path: "Cafe\u0301.md", Hash: "h"}, true},
	} {
		if got := isDestinationBaseline("old.md", "Café.md", tc.baseline); got != tc.want {
			t.Errorf("baseline = %+v, got %v, want %v", tc.baseline, got, tc.want)
		}
	}
}
