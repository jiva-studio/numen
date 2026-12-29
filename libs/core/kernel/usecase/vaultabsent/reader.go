package vaultabsent

import (
	"context"
	"errors"
	"io"
	pathpkg "path"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// reader is one vault's inner reader with the entries of its registry. A file present in the vault
// wins over the entry of the same path. An entry whose provider isServed says cannot serve it is not shown:
// nothing could fill it.
type reader struct {
	inner    vaultport.VaultReader
	absent   vaultport.AbsentFiles
	vault    domain.Vault
	isServed func(provider string) bool
}

func (r reader) listServedEntries(ctx context.Context) ([]vault.AbsentFile, error) {
	entries, err := r.absent.ListAbsentFiles(ctx, r.vault)
	if err != nil || r.isServed == nil {
		return entries, err
	}
	return slices.DeleteFunc(entries, func(entry vault.AbsentFile) bool { return !r.isServed(entry.Provider) }), nil
}

func (r reader) getServedEntry(ctx context.Context, path string) (vault.AbsentFile, bool, error) {
	entry, isListed, err := r.absent.GetAbsentFile(ctx, r.vault, path)
	if err != nil || !isListed || r.isServed == nil {
		return entry, isListed, err
	}
	return entry, r.isServed(entry.Provider), nil
}

func (r reader) WalkFiles(ctx context.Context, fn func(domain.FileStat) error) error {
	presentPaths := map[string]bool{}
	err := r.inner.WalkFiles(ctx, func(stat domain.FileStat) error {
		presentPaths[stat.Path] = true
		return fn(stat)
	})
	if err != nil {
		return err
	}
	entries, err := r.listServedEntries(ctx)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if presentPaths[entry.Path] {
			continue
		}
		if err := fn(getStat(entry)); err != nil {
			return err
		}
	}
	return nil
}

func (r reader) List(ctx context.Context, folder string) ([]domain.Entry, error) {
	entries, err := r.inner.List(ctx, folder)
	isMissing := errors.Is(err, edit.ErrNotExist)
	if err != nil && !isMissing {
		return nil, err
	}
	absent, err := r.listServedEntries(ctx)
	if err != nil {
		return nil, err
	}
	merged := mergeFolder(entries, absent, folder)
	if isMissing && len(merged) == 0 {
		return nil, edit.ErrNotExist
	}
	return merged, nil
}

func (r reader) Read(ctx context.Context, path string) ([]byte, error) {
	content, err := r.inner.Read(ctx, path)
	if err != nil {
		return nil, r.getReadError(ctx, path, err)
	}
	return content, nil
}

func (r reader) Open(ctx context.Context, path string) (io.ReadSeekCloser, error) {
	file, err := r.inner.Open(ctx, path)
	if err != nil {
		return nil, r.getReadError(ctx, path, err)
	}
	return file, nil
}

func (r reader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	stat, err := r.inner.StatFile(ctx, path)
	if !errors.Is(err, edit.ErrNotExist) {
		return stat, err
	}
	entry, isListed, lookupErr := r.getServedEntry(ctx, path)
	if lookupErr != nil {
		return domain.FileStat{}, lookupErr
	}
	if !isListed {
		return domain.FileStat{}, err
	}
	return getStat(entry), nil
}

func (r reader) getReadError(ctx context.Context, path string, readErr error) error {
	if !errors.Is(readErr, edit.ErrNotExist) {
		return readErr
	}
	_, isListed, err := r.absent.GetAbsentFile(ctx, r.vault, path)
	if err != nil {
		return err
	}
	if isListed {
		return vault.ErrFileAbsent
	}
	return readErr
}

func getStat(entry vault.AbsentFile) domain.FileStat {
	kind := domain.KindFile
	if domain.IsNoteFile(entry.Path) {
		kind = domain.KindNote
	}
	return domain.FileStat{
		Path: entry.Path, Kind: kind, Size: entry.Size, ModTime: entry.Mtime, Hash: strings.ToLower(entry.Hash), IsAbsent: true,
	}
}

func mergeFolder(entries []domain.Entry, absent []vault.AbsentFile, folder string) []domain.Entry {
	folder = strings.Trim(folder, "/")
	have := map[string]bool{}
	for _, entry := range entries {
		have[entry.Path] = true
	}
	for _, file := range absent {
		name, isDeeper, isInside := getChildName(folder, file.Path)
		if !isInside {
			continue
		}
		path := pathpkg.Join(folder, name)
		if have[path] {
			continue
		}
		have[path] = true
		entry := domain.Entry{Path: path, Name: name, IsFolder: isDeeper}
		if !isDeeper {
			stat := getStat(file)
			entry.Kind, entry.ModTime, entry.IsAbsent, entry.Provider = stat.Kind, file.Mtime, true, file.Provider
		}
		entries = append(entries, entry)
	}
	slices.SortStableFunc(entries, compareEntries)
	return entries
}

func getChildName(folder, path string) (name string, isFolder, isInside bool) {
	rest := path
	if folder != "" {
		var found bool
		if rest, found = strings.CutPrefix(path, folder+"/"); !found {
			return "", false, false
		}
	}
	name, _, isFolder = strings.Cut(rest, "/")
	return name, isFolder, name != ""
}

func compareEntries(a, b domain.Entry) int {
	if a.IsFolder != b.IsFolder {
		if a.IsFolder {
			return -1
		}
		return 1
	}
	return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
}
