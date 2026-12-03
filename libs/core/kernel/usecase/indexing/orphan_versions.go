package indexing

import (
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// OrphanVersions deletes the text versions of files that left the vault: their records, and the file
// the plugin that made each one keeps for it in its folder.
type OrphanVersions interface {
	// DeleteUnder deletes the versions of the file at the folder path and of everything under it,
	// except those of the paths in retained and of what lies under them. The folder "" is the whole vault.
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

func getUnlistedPaths(paths []string, listed []domain.FileStat) []string {
	isListed := make(map[string]bool, len(listed))
	for _, ref := range listed {
		isListed[ref.Path] = true
	}
	return slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return isListed[path] })
}
