package indexing

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// OrphanVersions deletes the text versions of files that were deleted from the vault: their records and their texts.
type OrphanVersions interface {
	// DeleteUnder deletes the versions of the file at the folder path and of everything under it,
	// except those of the paths in retained and of what lies under them.
	DeleteUnder(ctx context.Context, v domain.Vault, folder string, retained []string) error
}

// noOrphanVersions is a vault whose passes delete no text versions.
type noOrphanVersions struct{}

func (noOrphanVersions) DeleteUnder(context.Context, domain.Vault, string, []string) error {
	return nil
}

func deleteOrphanVersions(ctx context.Context, versions OrphanVersions, v domain.Vault, paths []string) error {
	var failed []error
	for _, path := range paths {
		if err := versions.DeleteUnder(ctx, v, path, nil); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}
