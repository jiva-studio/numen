package filesystem

import (
	"context"
	"io"
	"os"
	"path/filepath"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// ImportedFiles is the set of files a user supplied to this application, on a
// machine where supplied files are paths.
type ImportedFiles struct{}

func (ImportedFiles) GetName(handle string) string { return filepath.Base(handle) }

func (ImportedFiles) GetImportedFile(_ context.Context, handle string) (vaultdomain.ImportedFile, error) {
	// A link is not followed: what it points at is not what was passed.
	info, err := os.Lstat(handle)
	if err != nil {
		return vaultdomain.ImportedFile{}, err
	}
	return vaultdomain.ImportedFile{
		Name:     filepath.Base(handle),
		Handle:   handle,
		IsFolder: info.IsDir(),
		IsFile:   info.Mode().IsRegular(),
	}, nil
}

func (ImportedFiles) List(_ context.Context, handle string) ([]vaultdomain.ImportedFile, error) {
	target, err := os.ReadDir(handle)
	if err != nil {
		return nil, err
	}
	out := make([]vaultdomain.ImportedFile, 0, len(target))
	for _, one := range target {
		out = append(out, vaultdomain.ImportedFile{
			Name:   one.Name(),
			Handle: filepath.Join(handle, one.Name()),
		})
	}
	return out, nil
}

func (ImportedFiles) Open(_ context.Context, handle string) (io.ReadCloser, error) {
	return os.Open(handle)
}

// HasHandle compares folders by identity, not by path text: a link, or another
// letter case on a case-insensitive disk, names the same folder.
func (ImportedFiles) HasHandle(handle, vault, into string) bool {
	source, err := os.Stat(handle)
	if err != nil {
		return false
	}
	pos := filepath.Join(vault, filepath.FromSlash(into))
	for {
		if info, err := os.Stat(pos); err == nil && os.SameFile(source, info) {
			return true
		}
		parent := filepath.Dir(pos)
		if parent == pos {
			return false
		}
		pos = parent
	}
}
