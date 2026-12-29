package textversion

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
)

// MoveExclusion keeps the deletion of text versions apart from the moves of the app, which file the versions
// of the moved paths at their new paths only after the files moved.
type MoveExclusion interface {
	// ExcludeMoves waits for the moves of the vault in progress and holds back new ones until released.
	ExcludeMoves(ctx context.Context, v domain.Vault) (release func(), err error)
}

// TrashVersions deletes the text versions of files that were deleted from the vault. It deletes them while no move of
// the app is in progress, and keeps the versions of a path the vault holds something at by then: whoever
// found the path gone may have looked before a move filed versions at it. A version is kept while a file of the vault
// has its root, on this device or only listed, and is filed at that file. So is one that is filed at no file.
type TrashVersions struct {
	texts  *Texts
	moves  MoveExclusion
	report VaultReport
}

// NewTrashVersions returns the deletion over the texts, whose readers list every file of a vault. report receives a
// vault that lost a text.
func NewTrashVersions(texts *Texts, moves MoveExclusion, report VaultReport) TrashVersions {
	return TrashVersions{texts: texts, moves: moves, report: report}
}

// DeleteUnder deletes the records and the texts of the versions of the file at a path, or of everything
// under a folder, except those of the paths in kept and of what lies under them.
// A version that cannot be deleted does not stop the others; the failures are joined.
func (u TrashVersions) DeleteUnder(ctx context.Context, v domain.Vault, path string, kept []string) error {
	release, err := u.moves.ExcludeMoves(ctx, v)
	if err != nil {
		return err
	}
	defer release()
	gone, err := u.listGoneVersions(ctx, v, path, kept)
	if err != nil || len(gone) == 0 {
		return err
	}
	err = u.texts.records.deleteRecords(ctx, v, gone)
	u.report(v.ID)
	return err
}

func (u TrashVersions) listGoneVersions(ctx context.Context, v domain.Vault, path string, kept []string) ([]text.Record, error) {
	reader, err := u.texts.records.stores.OpenVersionReader(v)
	if err != nil {
		return nil, err
	}
	records, err := reader.ListVersionsUnder(ctx, path)
	if err != nil {
		return nil, err
	}
	vault, err := u.texts.records.readers.Open(v)
	if err != nil {
		return nil, err
	}
	retained := make(map[string]bool, len(kept))
	for _, path := range kept {
		retained[path] = true
	}
	var gone []text.Record
	for _, one := range records {
		if one.Version.Path == "" || isRetained(one.Version.Path, retained) {
			continue
		}
		if _, err := vault.StatFile(ctx, one.Version.Path); !errors.Is(err, edit.ErrNotExist) {
			continue
		}
		isKept, err := u.setCopyPath(ctx, v, reader, one)
		if err != nil {
			return nil, err
		}
		if !isKept {
			gone = append(gone, one)
		}
	}
	return gone, nil
}

func (u TrashVersions) setCopyPath(ctx context.Context, v domain.Vault, reader textport.VersionReader, one text.Record) (bool, error) {
	paths, err := reader.ListRootPaths(ctx, one.Root)
	if err != nil || len(paths) == 0 {
		return false, err
	}
	writer, err := u.texts.records.stores.OpenVersionWriter(v)
	if err != nil {
		return false, err
	}
	return true, writer.SetVersionPath(ctx, one.Version.File, paths[0])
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
