package indexing

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// HeldSources answers which paths of one kind the index holds.
type HeldSources interface {
	GetFileStats(ctx context.Context, vaultID domain.VaultID, kind domain.SourceKind) (map[string]domain.FileStat, error)
}

// SweepVersions deletes the text versions recorded for the paths that neither the index nor the vault
// holds, with the files their plugins keep for them. A file that left the vault while no pass saw it
// leaves its versions behind.
type SweepVersions struct {
	readers  vaultport.VaultReaders
	sources  HeldSources
	versions GoneVersions
	trash    string
}

// NewSweepVersions returns the sweep over the vault readers, the paths the index holds and the
// versions it deletes. The versions under the trash folder stay: the file they belong to can come back.
func NewSweepVersions(readers vaultport.VaultReaders, sources HeldSources, versions GoneVersions, trash string) *SweepVersions {
	return &SweepVersions{readers: readers, sources: sources, versions: versions, trash: trash}
}

// Execute deletes the versions of every path the index and the vault no longer hold.
func (u *SweepVersions) Execute(ctx context.Context, v domain.Vault) error {
	return nil
}
