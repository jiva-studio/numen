package indexing

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// OrphanVersions deletes the text versions of files that left the vault: their records, and the file
// the plugin that made each one keeps for it in its folder.
type OrphanVersions interface {
	// DeleteUnder deletes the versions of the file at the folder path and of everything under it,
	// except those of the paths in retained and of what lies under them. The folder "" is the whole vault.
	DeleteUnder(ctx context.Context, v domain.Vault, folder string, retained []string) error
}

// MoveExclusion keeps the deletion of text versions apart from the moves of the app, which file the versions
// of the moved paths at their new paths only after the files moved.
type MoveExclusion interface {
	// ExcludeMoves waits for the moves of the vault in progress and holds back new ones until released.
	ExcludeMoves(ctx context.Context, v domain.Vault) (release func(), err error)
}

// GoneVersions deletes the text versions of the paths a pass found gone. A path is checked again once no move
// of the app is in progress, and its versions are kept when the vault holds something at it by then.
// The zero value deletes nothing.
type GoneVersions struct {
	versions OrphanVersions
	moves    MoveExclusion
}

// NewGoneVersions returns the deletion of the versions, apart from the moves of the app.
func NewGoneVersions(versions OrphanVersions, moves MoveExclusion) GoneVersions {
	return GoneVersions{versions: versions, moves: moves}
}

func (g GoneVersions) deletePaths(ctx context.Context, readers vaultport.VaultReaders, v domain.Vault, paths []string) error {
	if g.versions == nil || len(paths) == 0 {
		return nil
	}
	release, err := g.moves.ExcludeMoves(ctx, v)
	if err != nil {
		return err
	}
	defer release()
	reader, err := readers.Open(v)
	if err != nil {
		return err
	}
	var failed []error
	for _, path := range paths {
		if _, err := reader.StatFile(ctx, path); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := g.versions.DeleteUnder(ctx, v, path, nil); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// deleteAllExcept deletes the versions of every path outside what collect answers. collect runs once no move
// of the app is in progress, and no move starts before the versions are deleted.
func (g GoneVersions) deleteAllExcept(ctx context.Context, v domain.Vault, collect func() ([]string, error)) error {
	if g.versions == nil {
		return nil
	}
	release, err := g.moves.ExcludeMoves(ctx, v)
	if err != nil {
		return err
	}
	defer release()
	retained, err := collect()
	if err != nil {
		return err
	}
	if err := g.versions.DeleteUnder(ctx, v, "", retained); err != nil {
		return fmt.Errorf("delete the text versions %s no longer holds: %w", v.Name, err)
	}
	return nil
}

func getUnlistedPaths(paths []string, listed []domain.FileStat) []string {
	isListed := make(map[string]bool, len(listed))
	for _, ref := range listed {
		isListed[ref.Path] = true
	}
	return slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return isListed[path] })
}
