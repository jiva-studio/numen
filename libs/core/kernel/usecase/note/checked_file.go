package note

import (
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func countMatchingFiles(
	ctx context.Context, reader vaultport.VaultReader, path string, baseline *domain.FileStat,
) (int, error) {
	if baseline == nil {
		return countFiles(ctx, reader, path, true)
	}
	if _, err := reader.StatFile(ctx, path); err != nil {
		return 0, err
	}
	hash, err := hashFile(ctx, reader, path)
	if errors.Is(err, edit.ErrNotExist) {
		return 0, fmt.Errorf("%s is gone since it was read: %w", path, edit.ErrStale)
	}
	if err != nil {
		return 0, err
	}
	if hash != baseline.Hash {
		return 0, fmt.Errorf("%s changed since it was read: %w", path, edit.ErrStale)
	}
	return 1, nil
}

func countFiles(ctx context.Context, reader vaultport.VaultReader, path string, canCountFolder bool) (int, error) {
	_, statErr := reader.StatFile(ctx, path)
	if statErr == nil {
		return 1, nil
	}
	if !errors.Is(statErr, edit.ErrNotExist) && !(canCountFolder && errors.Is(statErr, edit.ErrNotANote)) {
		return 0, statErr
	}
	prefix := path + "/"
	if errors.Is(statErr, edit.ErrNotANote) {
		prefix = pathpkg.Clean(path) + "/"
	}
	count := 0
	err := reader.WalkFiles(ctx, func(stat domain.FileStat) error {
		if strings.HasPrefix(stat.Path, prefix) {
			count++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if count > 0 {
		return count, nil
	}
	if errors.Is(statErr, edit.ErrNotExist) {
		return 0, fmt.Errorf("%s: %w", path, edit.ErrNotExist)
	}
	return 0, checkEmptyFolder(ctx, reader, path, statErr)
}

func checkEmptyFolder(ctx context.Context, reader vaultport.VaultReader, path string, statErr error) error {
	_, err := reader.List(ctx, path)
	if errors.Is(err, edit.ErrNotExist) {
		return statErr
	}
	if err != nil {
		return err
	}

	folder := pathpkg.Clean(path)
	for folder != "" {
		dir, name := pathpkg.Split(folder)
		dir = strings.TrimSuffix(dir, "/")
		entries, err := reader.List(ctx, dir)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(entries, func(entry domain.Entry) bool { return entry.IsFolder && entry.Name == name }) {
			return statErr
		}
		folder = dir
	}
	return nil
}

func hashFile(ctx context.Context, reader vaultport.VaultReader, path string) (_ string, err error) {
	if _, err := reader.StatFile(ctx, path); err != nil {
		return "", err
	}
	file, err := reader.Open(ctx, path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return domain.HashReader(file)
}

type fileMove interface {
	Execute(ctx context.Context, v domain.Vault, from, to string) (domain.MoveResult, bool, error)
	moveAlias(ctx context.Context, v domain.Vault, from, to, hash string) (int, error)
}

// MoveCheckedFile moves a file that matches its baseline. A nil baseline accepts
// a file or folder and counts the files moved.
type MoveCheckedFile struct {
	move    fileMove
	readers vaultport.VaultReaders
}

func NewMoveChecked(move fileMove, readers vaultport.VaultReaders) MoveCheckedFile {
	return MoveCheckedFile{move: move, readers: readers}
}

// Execute returns edit.ErrStale for a file that changed since the baseline, and edit.ErrNotExist for a path with
// no file or folder.
func (u MoveCheckedFile) Execute(ctx context.Context, v domain.Vault, from, to string, baseline *domain.FileStat) (int, error) {
	if isDestinationBaseline(from, to, baseline) {
		return u.move.moveAlias(ctx, v, from, to, baseline.Hash)
	}
	reader, err := u.readers.Open(v)
	if err != nil {
		return 0, err
	}
	count, err := countMatchingFiles(ctx, reader, from, baseline)
	if err != nil {
		return 0, err
	}
	if baseline == nil {
		from = pathpkg.Clean(from)
	}
	_, _, err = u.move.Execute(ctx, v, from, to)
	if errors.Is(err, edit.ErrNoNote) {
		err = fmt.Errorf("%s: %w", from, edit.ErrNotExist)
	}
	if err != nil {
		return 0, err
	}
	return count, nil
}

func isDestinationBaseline(from, to string, baseline *domain.FileStat) bool {
	if baseline == nil || baseline.Hash == "" || baseline.Path == from {
		return false
	}
	return norm.NFC.String(baseline.Path) == norm.NFC.String(to)
}

// RemoveCheckedFile moves a file to the trash. A baseline must match the file; a nil baseline accepts any file. It returns
// the count of files removed.
type RemoveCheckedFile struct {
	remove  RemoveFile
	readers vaultport.VaultReaders
}

func NewRemoveChecked(remove RemoveFile, readers vaultport.VaultReaders) RemoveCheckedFile {
	return RemoveCheckedFile{remove: remove, readers: readers}
}

// Execute returns edit.ErrStale for a file that changed since the baseline, and edit.ErrNotExist for a path with
// no file. It returns edit.ErrNotANote for a folder.
func (u RemoveCheckedFile) Execute(ctx context.Context, v domain.Vault, path string, baseline *domain.FileStat) (int, error) {
	count := 1
	if baseline == nil {
		reader, err := u.readers.Open(v)
		if err != nil {
			return 0, err
		}
		count, err = countFiles(ctx, reader, path, false)
		if err != nil {
			return 0, err
		}
	}
	if _, _, err := u.remove.execute(ctx, v, path, baseline); err != nil {
		if errors.Is(err, edit.ErrNoNote) {
			return 0, fmt.Errorf("%s: %w", path, edit.ErrNotExist)
		}
		return 0, err
	}
	return count, nil
}
