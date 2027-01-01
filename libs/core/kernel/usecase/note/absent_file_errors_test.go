package note

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

type absentRegistry struct {
	vaultport.AbsentFiles
	files     []vault.AbsentFile
	removed   []string
	added     []vault.AbsentFile
	listErr   error
	removeErr error
	saveErr   error
}

func (r *absentRegistry) ListAbsentFiles(context.Context, domain.Vault) ([]vault.AbsentFile, error) {
	return r.files, r.listErr
}

func (r *absentRegistry) RemoveAbsentFiles(_ context.Context, _ domain.Vault, paths []string) error {
	r.removed = paths
	return r.removeErr
}

func (r *absentRegistry) PutAbsentFiles(_ context.Context, _ domain.Vault, files []vault.AbsentFile) error {
	r.added = files
	return r.saveErr
}

func TestMovingAbsentFilesStopsAtTheFirstRegistryFailure(t *testing.T) {
	failure := errors.New("registry failed")
	for _, tc := range []struct {
		registry *absentRegistry
		removed  int
		added    int
	}{
		{&absentRegistry{listErr: failure}, 0, 0},
		{&absentRegistry{removeErr: failure}, 2, 0},
		{&absentRegistry{saveErr: failure}, 2, 2},
	} {
		tc.registry.files = []vault.AbsentFile{{Path: "books/a.pdf"}, {Path: "books/b.pdf"}, {Path: "bookshelf/c.pdf"}}
		_, err := (movedFiles{absent: tc.registry}).MoveAbsent(t.Context(), domain.Vault{ID: "v1"}, "books", "archive")
		if !errors.Is(err, failure) || len(tc.registry.removed) != tc.removed || len(tc.registry.added) != tc.added {
			t.Errorf("removed = %v, added = %v, error = %v", tc.registry.removed, tc.registry.added, err)
		}
	}
}

func TestRemovingAbsentFilesMatchesExactPathsAndDescendants(t *testing.T) {
	registry := &absentRegistry{files: []vault.AbsentFile{{Path: "books"}, {Path: "books/a.pdf"}, {Path: "bookshelf/b.pdf"}}}
	remove := Remove{absent: registry}
	n, err := remove.removeAbsent(t.Context(), domain.Vault{ID: "v1"}, "books")
	if err != nil || n != 2 || !slices.Equal(registry.removed, []string{"books", "books/a.pdf"}) {
		t.Errorf("count = %d, removed = %v, error = %v", n, registry.removed, err)
	}
	registry.removed = nil
	if n, err := remove.removeAbsent(t.Context(), domain.Vault{ID: "v1"}, "missing"); err != nil || n != 0 || registry.removed != nil {
		t.Errorf("missing path: count = %d, removed = %v, error = %v", n, registry.removed, err)
	}
	registry.listErr = errors.New("list failed")
	if n, err := remove.removeAbsent(t.Context(), domain.Vault{ID: "v1"}, "books"); !errors.Is(err, registry.listErr) || n != 0 || registry.removed != nil {
		t.Errorf("failed list: count = %d, removed = %v, error = %v", n, registry.removed, err)
	}
}
