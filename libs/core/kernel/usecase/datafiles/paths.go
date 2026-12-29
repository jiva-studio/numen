// Package datafiles holds the scenarios that act on the files of the service folder of a vault that the core and
// the plugins declare as data of the vault. Every other file of that folder is outside the vault for them.
package datafiles

import (
	"context"
	"errors"
	"fmt"
	"io"
	pathpkg "path"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultdata"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// Paths finds the declared entry of a path of a vault. Folder is the service folder of a vault, and ListEntries
// returns the entries declared at the time of the call.
type Paths struct {
	Folder      string
	ListEntries func() []vaultdata.Entry
}

// IsInServiceFolder reports whether the path leads into the service folder.
func (p Paths) IsInServiceFolder(path string) bool {
	clean := pathpkg.Clean("/" + strings.ReplaceAll(path, `\`, "/"))
	first, _, _ := strings.Cut(strings.TrimPrefix(clean, "/"), "/")
	return strings.EqualFold(first, p.Folder)
}

// find returns the name in the service folder of the path, and the entry that names it. A path no entry names
// returns vault.ErrOutside.
func (p Paths) find(path string) (string, vaultdata.Entry, error) {
	name, isInFolder := strings.CutPrefix(path, p.Folder+"/")
	if isInFolder && p.ListEntries != nil {
		for _, entry := range p.ListEntries() {
			if entry.IsNaming(name) {
				return name, entry, nil
			}
		}
	}
	return "", vaultdata.Entry{}, fmt.Errorf("%s: %w", path, vault.ErrOutside)
}

func (p Paths) getPath(name string) string { return p.Folder + "/" + name }

// stat returns the stat of the file at a declared path, with the hash of its content.
func stat(
	ctx context.Context, files vaultport.DataReader, v domain.Vault, path, name string,
) (_ domain.FileStat, err error) {
	found, err := files.Stat(ctx, v, name)
	if err != nil {
		return domain.FileStat{}, err
	}
	file, err := files.Open(ctx, v, name)
	if err != nil {
		return domain.FileStat{}, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if found.Hash, err = domain.HashReader(file); err != nil {
		return domain.FileStat{}, err
	}
	found.Path, found.Kind = path, domain.KindFile
	return found, nil
}

// checkBaseline returns edit.ErrStale for a file that changed since the baseline. A zero baseline takes any file.
func checkBaseline(
	ctx context.Context, files vaultport.DataReader, v domain.Vault, path, name string, baseline domain.FileStat,
) error {
	if baseline.IsZero() {
		return nil
	}
	now, err := stat(ctx, files, v, path, name)
	if errors.Is(err, edit.ErrNotExist) {
		return fmt.Errorf("%s is gone since it was read: %w", path, edit.ErrStale)
	}
	if err != nil {
		return err
	}
	isSame := now.Hash == baseline.Hash
	if baseline.Hash == "" {
		isSame = now.Size == baseline.Size && now.ModTime.Equal(baseline.ModTime)
	}
	if !isSame {
		return fmt.Errorf("%s changed since it was read: %w", path, edit.ErrStale)
	}
	return nil
}

func readFrom(file io.ReadSeeker, path string, start, length int64) ([]byte, error) {
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek %s: %w", path, err)
	}
	content, err := io.ReadAll(io.LimitReader(file, length))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return content, nil
}
