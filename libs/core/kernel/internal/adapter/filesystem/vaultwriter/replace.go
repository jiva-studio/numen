package vaultwriter

import (
	"bytes"
	"context"
	"path/filepath"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

// fileWriter replaces any file of a vault outside its service folder that the vault does not ignore.
type fileWriter struct{ vault *VaultWriter }

// WriteFile replaces the file at path as Write replaces a note.
func (f fileWriter) WriteFile(ctx context.Context, path string, content []byte, stat domain.FileStat) (vault.WriteResult, error) {
	return replacement{vault: f.vault, isWritable: f.vault.isWritableFile}.write(ctx, path, content, stat)
}

// replacement replaces a whole file of a vault at a path isWritable admits.
type replacement struct {
	vault      *VaultWriter
	isWritable func(string) bool
}

func (r replacement) write(ctx context.Context, path string, content []byte, stat domain.FileStat) (_ vault.WriteResult, err error) {
	w := r.vault
	if ctx.Err() != nil {
		return vault.WriteResult{}, ctx.Err()
	}
	target, err := w.resolveWritableFile(path, r.isWritable)
	if err != nil {
		return vault.WriteResult{}, err
	}
	root, name, err := w.openRoot(target)
	if err != nil {
		return vault.WriteResult{}, err
	}
	defer closeAndJoin(&err, root)

	// The baseline is compared and the file replaced under one lock: with two locks, two writers with one
	// baseline both pass the comparison.
	w.lock.write.Lock()
	defer w.lock.write.Unlock()
	mode, err := getWriteMode(ctx, root, name, path, stat)
	if err != nil {
		return vault.WriteResult{}, err
	}

	if err := createParents(root, filepath.Dir(name), path); err != nil {
		return vault.WriteResult{}, err
	}
	written, err := atomicfile.Replace(ctx, root, name, bytes.NewReader(content), mode)
	if err != nil {
		return vault.WriteResult{}, err
	}
	version := w.lock.version.Add(1)
	replaced := domain.FileStat{Path: path, Size: written.Size, ModTime: written.ModTime, Hash: written.Hash, Version: version}
	return vault.WriteResult{Stat: replaced, Version: version}, nil
}
