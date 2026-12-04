package hostvault

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// IndexRefresh brings the notes a plugin writes up to date in the index of their vault.
type IndexRefresh struct {
	refresh indexing.Refresh
}

// NewIndexRefresh returns the refresh of the index over refresh.
func NewIndexRefresh(refresh indexing.Refresh) IndexRefresh {
	return IndexRefresh{refresh: refresh}
}

// UpdateIndex reads the notes at the paths of the vault into the index.
func (r IndexRefresh) UpdateIndex(ctx context.Context, v domain.Vault, paths []string) error {
	_, err := r.refresh.Execute(ctx, v, paths)
	return err
}
