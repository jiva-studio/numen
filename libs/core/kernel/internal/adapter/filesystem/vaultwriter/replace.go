package vaultwriter

import (
	"bytes"
	"context"
	"io/fs"
	"os"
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
	w.lock.copies.RLock()
	defer w.lock.copies.RUnlock()
	w.lock.write.Lock()
	defer w.lock.write.Unlock()
	mode, err := getWriteMode(ctx, root, name, path, stat)
	if err != nil {
		return vault.WriteResult{}, err
	}

	found, recorded := w.record.readBefore(ctx, root, name, path)
	if err := createParents(root, filepath.Dir(name), path); err != nil {
		return vault.WriteResult{}, err
	}
	written, err := replaceFile(ctx, root, name, content, mode)
	if err != nil {
		return vault.WriteResult{}, err
	}
	if recorded {
		w.record.recordWrite(ctx, path, found, content, written.Hash)
	}
	version := w.lock.version.Add(1)
	replaced := domain.FileStat{Path: path, Size: written.Size, ModTime: written.ModTime, Hash: written.Hash, Version: version}
	return vault.WriteResult{Stat: replaced, Version: version}, nil
}

func replaceFile(ctx context.Context, root *os.Root, name string, content []byte, mode fs.FileMode) (atomicfile.Stat, error) {
	linked, err := isHardLinked(root, name)
	if err != nil {
		return atomicfile.Stat{}, err
	}
	if !linked {
		return atomicfile.Replace(ctx, root, name, bytes.NewReader(content), mode)
	}
	return writeInPlace(root, name, content)
}

func writeInPlace(root *os.Root, name string, content []byte) (_ atomicfile.Stat, err error) {
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return atomicfile.Stat{}, err
	}
	defer closeAndJoin(&err, file)
	if _, err := file.Write(content); err != nil {
		return atomicfile.Stat{}, err
	}
	if err := file.Sync(); err != nil {
		return atomicfile.Stat{}, err
	}
	info, err := file.Stat()
	if err != nil {
		return atomicfile.Stat{}, err
	}
	return atomicfile.Stat{Size: info.Size(), ModTime: info.ModTime(), Hash: domain.HashContent(content)}, nil
}
