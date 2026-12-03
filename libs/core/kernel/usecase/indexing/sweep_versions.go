package indexing

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// IndexedPaths answers which paths of one kind the index holds.
type IndexedPaths interface {
	GetFileStats(ctx context.Context, vaultID domain.VaultID, kind domain.SourceKind) (map[string]domain.FileStat, error)
}

// SweepVersions deletes the text versions recorded for the paths that neither the index nor the vault
// holds, with the files their plugins keep for them. A file that left the vault while no pass saw it
// leaves its versions behind.
type SweepVersions struct {
	readers  vaultport.VaultReaders
	sources  IndexedPaths
	versions GoneVersions
	trash    string
}

// NewSweepVersions returns the sweep over the vault readers, the paths the index holds and the
// versions it deletes. Versions under the trash folder are not deleted: restoring a file from the trash restores them.
func NewSweepVersions(readers vaultport.VaultReaders, sources IndexedPaths, versions GoneVersions, trash string) *SweepVersions {
	return &SweepVersions{readers: readers, sources: sources, versions: versions, trash: trash}
}

// Execute deletes the versions of every path the index and the vault no longer hold.
func (u *SweepVersions) Execute(ctx context.Context, v domain.Vault) error {
	return u.versions.deleteAllExcept(ctx, v, func() ([]string, error) { return u.getPresentPaths(ctx, v) })
}

func (u *SweepVersions) getPresentPaths(ctx context.Context, v domain.Vault) ([]string, error) {
	present := []string{u.trash}
	for _, kind := range []domain.SourceKind{domain.KindNote, domain.KindFile} {
		stats, err := u.sources.GetFileStats(ctx, v.ID, kind)
		if err != nil {
			return nil, fmt.Errorf("read the index of %s: %w", v.Name, err)
		}
		for path := range stats {
			present = append(present, path)
		}
	}
	// A file no pass has recorded yet is still in the vault.
	reader, err := u.readers.Open(v)
	if err != nil {
		return nil, err
	}
	if err := reader.WalkFiles(ctx, func(ref domain.FileStat) error {
		present = append(present, ref.Path)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("walk %s: %w", v.Name, err)
	}
	return present, nil
}
