// Package conflictcopy puts the version of a file that a save replaces beside the file.
package conflictcopy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

const (
	maxSaveAttempts = 4
	maxCopyNumber   = 100
)

// Files creates and reads the copies. Create returns vault.ErrAlreadyExists for a path that holds a file.
type Files struct {
	Create func(ctx context.Context, path string, content []byte) error
	Read   func(ctx context.Context, path string) ([]byte, error)
}

// Keep puts content beside the file at path and returns the path of the copy. A copy of the day that already holds the
// content is returned and no other is made. No free name is domain.ErrNoFreeName and edit.ErrStale.
func Keep(ctx context.Context, files Files, path string, day time.Time, content []byte) (string, error) {
	for number := 1; number <= maxCopyNumber; number++ {
		named, hasRoom := domain.GetConflictCopyPath(path, day, number)
		if !hasRoom {
			break
		}
		// The folder keeps the spelling it has on disk, which can be in another normal form than the name.
		copyPath := pathpkg.Join(pathpkg.Dir(path), pathpkg.Base(named))
		err := files.Create(ctx, copyPath, content)
		if errors.Is(err, vault.ErrAlreadyExists) && !files.isHeldAt(ctx, copyPath, content) {
			continue
		}
		if err != nil && !errors.Is(err, vault.ErrAlreadyExists) {
			return "", fmt.Errorf("keep the other version of %s: %w", path, err)
		}
		return copyPath, nil
	}
	return "", fmt.Errorf("keep the other version of %s: %w: %w", path, domain.ErrNoFreeName, edit.ErrStale)
}

func (f Files) isHeldAt(ctx context.Context, copyPath string, content []byte) bool {
	held, err := f.Read(ctx, copyPath)
	return err == nil && bytes.Equal(held, content)
}

// Save runs write again while the file changes under it, which write returns as edit.ErrStale, and returns that error
// when the file changes at every attempt.
func Save[T any](write func() (T, error)) (T, error) {
	for attempt := 1; ; attempt++ {
		written, err := write()
		if attempt == maxSaveAttempts || !errors.Is(err, edit.ErrStale) || errors.Is(err, domain.ErrNoFreeName) {
			return written, err
		}
	}
}
