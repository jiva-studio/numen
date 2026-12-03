package indexing

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// GoneVersions deletes the text versions of files that left the vault: their records, and the file
// the plugin that made each one keeps for it in its folder.
type GoneVersions interface {
	// DeleteUnder deletes the versions of the file at the folder path and of everything under it,
	// except those of the paths in kept and of what lies under them. The folder "" is the whole vault.
	DeleteUnder(ctx context.Context, v domain.Vault, folder string, kept []string) error
}

// noGoneVersions is a vault whose passes delete no text versions.
type noGoneVersions struct{}

func (noGoneVersions) DeleteUnder(context.Context, domain.Vault, string, []string) error { return nil }

func deleteGoneVersions(ctx context.Context, versions GoneVersions, v domain.Vault, paths []string) error {
	return nil
}

func getUnlistedPaths(paths []string, listed []domain.FileStat) []string {
	isListed := make(map[string]bool, len(listed))
	for _, ref := range listed {
		isListed[ref.Path] = true
	}
	return slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return isListed[path] })
}
