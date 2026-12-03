package textversion

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// TrashVersions deletes the text versions of files that are gone for good.
type TrashVersions struct {
	stores VersionStores
	files  TextFileStores
}

func NewTrashVersions(stores VersionStores, files TextFileStores) TrashVersions {
	return TrashVersions{stores: stores, files: files}
}

// DeleteUnder deletes the records and the files of the versions of everything
// under a folder, except those of the paths in kept and of what lies under them.
// The folder "" is the whole vault. A version that cannot be deleted does not
// stop the others; the failures are joined.
func (u TrashVersions) DeleteUnder(ctx context.Context, v domain.Vault, folder string, kept []string) error {
	reader, err := u.stores.OpenVersionReader(v)
	if err != nil {
		return err
	}
	versions, err := reader.GetVersionsUnder(ctx, folder)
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
	retained := make(map[string]bool, len(kept))
	for _, path := range kept {
		retained[path] = true
	}
	var failed []error
	for _, one := range versions {
		if isRetained(one.Path, retained) {
			continue
		}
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
