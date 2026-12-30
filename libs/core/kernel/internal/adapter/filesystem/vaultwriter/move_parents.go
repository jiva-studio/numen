package vaultwriter

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

func renameToTarget(ctx context.Context, root *os.Root, ends moveEnds, hasBaseline bool) error {
	if !hasBaseline {
		if _, err := root.Lstat(ends.leaves); err != nil {
			return err
		}
	}
	created, err := createMoveParents(root, filepath.Dir(ends.arrives), ends.to)
	if err == nil && hasBaseline {
		err = ctx.Err()
	}
	if err == nil {
		err = atomicfile.Rename(ctx, root, ends.leaves, ends.arrives)
	}
	if err != nil {
		return errors.Join(err, removeMoveParents(root, created))
	}
	return nil
}

type moveParent struct {
	path string
	info fs.FileInfo
}

// Only a successful Mkdir gives this move a folder to remove on failure.
func createMoveParents(root *os.Root, dir, target string) ([]moveParent, error) {
	if dir == "." {
		return nil, nil
	}
	info, err := root.Stat(dir)
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, checkMoveParent(info, err, target)
	}
	created, err := createMoveParents(root, filepath.Dir(dir), target)
	if err != nil {
		return created, err
	}
	err = root.Mkdir(dir, 0o755)
	if errors.Is(err, fs.ErrExist) {
		info, err = root.Stat(dir)
		return created, checkMoveParent(info, err, target)
	}
	if err != nil {
		return created, err
	}
	info, err = root.Lstat(dir)
	if err != nil {
		return created, err
	}
	return append(created, moveParent{path: dir, info: info}), nil
}

func checkMoveParent(info fs.FileInfo, err error, target string) error {
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("make %s: %w", target, vault.ErrAlreadyExists)
	}
	return nil
}

func removeMoveParents(root *os.Root, created []moveParent) error {
	for _, dir := range slices.Backward(created) {
		info, err := root.Lstat(dir.path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || !os.SameFile(dir.info, info) {
			return nil
		}
		if err := root.Remove(dir.path); !isGone(err) {
			return err
		}
	}
	return nil
}
