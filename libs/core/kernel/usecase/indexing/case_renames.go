package indexing

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

func findCaseRenamed(ctx context.Context, reader vaultport.VaultReader, paths []string) (map[string]bool, error) {
	folded := make(map[string][]string, len(paths))
	for _, p := range paths {
		key := strings.ToLower(p)
		if !slices.Contains(folded[key], p) {
			folded[key] = append(folded[key], p)
		}
	}
	listed := make(map[string]map[string]bool)
	renamed := make(map[string]bool)
	for _, group := range folded {
		if len(group) < 2 {
			continue
		}
		for _, p := range group {
			stored, err := listStoredPaths(ctx, reader, listed, getFolder(p))
			if err != nil {
				return nil, err
			}
			if stored != nil && !stored[p] {
				renamed[p] = true
			}
		}
	}
	return renamed, nil
}

func getFolder(p string) string {
	if folder := path.Dir(p); folder != "." {
		return folder
	}
	return ""
}

func listStoredPaths(
	ctx context.Context, reader vaultport.VaultReader, listed map[string]map[string]bool, folder string,
) (map[string]bool, error) {
	if stored, ok := listed[folder]; ok {
		return stored, nil
	}
	entries, err := reader.List(ctx, folder)
	if errors.Is(err, edit.ErrNotExist) {
		listed[folder] = nil
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	stored := make(map[string]bool, len(entries))
	for _, entry := range entries {
		stored[entry.Path] = true
	}
	listed[folder] = stored
	return stored, nil
}
