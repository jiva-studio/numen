package textversion

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// MoveExclusion keeps the deletion of text versions apart from the moves of the app, which file the versions
// of the moved paths at their new paths only after the files moved.
type MoveExclusion interface {
	// ExcludeMoves waits for the moves of the vault in progress and holds back new ones until released.
	ExcludeMoves(ctx context.Context, v domain.Vault) (release func(), err error)
}

// TrashVersions deletes the text versions of files that are gone for good. It deletes them while no move of
// the app is in progress, and keeps the versions of a path the vault holds something at by then: whoever
// found the path gone may have looked before a move filed versions at it.
type TrashVersions struct {
	stores  VersionStores
	files   TextFileStores
	readers vaultport.VaultReaders
	moves   MoveExclusion
}

func NewTrashVersions(stores VersionStores, files TextFileStores, readers vaultport.VaultReaders, moves MoveExclusion) TrashVersions {
	return TrashVersions{stores: stores, files: files, readers: readers, moves: moves}
}

// DeleteUnder deletes the records and the files of the versions of everything
// under a folder, except those of the paths in kept and of what lies under them.
// The folder "" is the whole vault. A version that cannot be deleted does not
// stop the others; the failures are joined.
func (u TrashVersions) DeleteUnder(ctx context.Context, v domain.Vault, folder string, kept []string) error {
	release, err := u.moves.ExcludeMoves(ctx, v)
	if err != nil {
		return err
	}
	defer release()
	versions, err := u.getGoneVersions(ctx, v, folder, kept)
	if err != nil {
		return err
	}
	writer, err := u.stores.OpenVersionWriter(v)
	if err != nil {
		return err
	}
	files, err := u.files.Open(v)
	if err != nil {
		return err
	}
	var failed []error
	for _, one := range versions {
		if err := writer.RemoveVersion(ctx, one.Path, one.GetID()); err != nil {
			failed = append(failed, fmt.Errorf("remove version %s of %s: %w", one.GetID(), one.Path, err))
			continue
		}
		if err := files.DeleteTextFile(ctx, one.PluginID, one.File); err != nil {
			failed = append(failed, fmt.Errorf("delete the file %s of %s: %w", one.File, one.PluginID, err))
		}
	}
	return errors.Join(failed...)
}

func (u TrashVersions) getGoneVersions(ctx context.Context, v domain.Vault, folder string, kept []string) ([]domain.TextVersion, error) {
	reader, err := u.stores.OpenVersionReader(v)
	if err != nil {
		return nil, err
	}
	versions, err := reader.GetVersionsUnder(ctx, folder)
	if err != nil {
		return nil, err
	}
	vault, err := u.readers.Open(v)
	if err != nil {
		return nil, err
	}
	retained := make(map[string]bool, len(kept))
	for _, path := range kept {
		retained[path] = true
	}
	var gone []domain.TextVersion
	for _, one := range versions {
		if isRetained(one.Path, retained) {
			continue
		}
		if _, err := vault.StatFile(ctx, one.Path); !errors.Is(err, edit.ErrNotExist) {
			continue
		}
		gone = append(gone, one)
	}
	return gone, nil
}

func isRetained(path string, retained map[string]bool) bool {
	for {
		if retained[path] {
			return true
		}
		end := strings.LastIndexByte(path, '/')
		if end < 0 {
			return false
		}
		path = path[:end]
	}
}
