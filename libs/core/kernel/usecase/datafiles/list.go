package datafiles

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultdata"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// EntryFiles is one declared entry and the files it names. The mask and the paths of the files are paths of the vault.
type EntryFiles struct {
	Entry vaultdata.Entry
	Files []domain.FileStat
}

// List lists every declared entry, also one without files.
type List struct {
	paths Paths
	files vaultport.DataReader
}

// NewList returns the listing of the declared files of a vault.
func NewList(paths Paths, files vaultport.DataReader) *List {
	return &List{paths: paths, files: files}
}

// Execute returns the entries in the order they are declared, each with its files, without their hashes.
func (u *List) Execute(ctx context.Context, v domain.Vault) ([]EntryFiles, error) {
	if u.paths.ListEntries == nil {
		return nil, nil
	}
	var out []EntryFiles
	for _, entry := range u.paths.ListEntries() {
		found, err := u.files.List(ctx, v, entry.GetFolder())
		if err != nil {
			return nil, err
		}
		listed := EntryFiles{Entry: entry}
		listed.Entry.Mask = u.paths.getPath(entry.Mask)
		for _, one := range found {
			if entry.IsNaming(one.Path) {
				one.Path, one.Kind = u.paths.getPath(one.Path), domain.KindFile
				listed.Files = append(listed.Files, one)
			}
		}
		out = append(out, listed)
	}
	return out, nil
}
