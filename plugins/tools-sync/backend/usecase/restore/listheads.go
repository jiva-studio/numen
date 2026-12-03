package restore

import (
	"context"
	"sort"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// HeadDeps are what ListVaultHeads needs.
type HeadDeps struct {
	Identity       ports.Identity
	Chain          ports.Chain
	Revisions      ports.RevisionReader
	RevisionFormat note.RevisionFormat
}

// ListVaultHeads lists the heads of the live files of a synced vault the way a recovery reads them.
type ListVaultHeads struct{ reader headReader }

// NewListVaultHeads returns the use case over the dependencies.
func NewListVaultHeads(deps HeadDeps) *ListVaultHeads {
	return &ListVaultHeads{reader: headReader{identity: deps.Identity, chain: deps.Chain, revisions: deps.Revisions, format: deps.RevisionFormat}}
}

// Execute reads every page of the vault from the first revision and returns the live files whose revision verified and
// whose path could be opened with a key of the vault, by path.
func (u *ListVaultHeads) Execute(ctx context.Context, vault transfer.Vault) ([]domain.Head, error) {
	found, err := u.reader.read(ctx, vault)
	if err != nil {
		return nil, err
	}
	live := make([]domain.Head, 0, len(found.byFile))
	for _, head := range found.byFile {
		if !head.IsDeleted && head.Path != "" {
			live = append(live, head)
		}
	}
	sort.Slice(live, func(i, j int) bool { return live[i].Path < live[j].Path })
	return live, nil
}
