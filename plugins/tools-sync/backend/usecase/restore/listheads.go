package restore

import (
	"context"
	"sort"

	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/serverheads"
)

// ListVaultHeads lists the heads of the live files of a synced vault the way a recovery reads them.
type ListVaultHeads struct{ reader serverheads.Reader }

// NewListVaultHeads returns the use case over the dependencies.
func NewListVaultHeads(deps serverheads.Deps) *ListVaultHeads {
	return &ListVaultHeads{reader: serverheads.NewReader(deps)}
}

// Execute reads every page of the vault from the first revision and returns the live files whose revision verified and
// whose path could be opened with a key of the vault, by path.
func (u *ListVaultHeads) Execute(ctx context.Context, vault transfer.Vault) ([]domain.Head, error) {
	found, err := u.reader.Read(ctx, vault)
	if err != nil {
		return nil, err
	}
	live := make([]domain.Head, 0, len(found.ByFile))
	for _, head := range found.ByFile {
		if !head.IsDeleted && head.Path != "" {
			live = append(live, head)
		}
	}
	sort.Slice(live, func(i, j int) bool { return live[i].Path < live[j].Path })
	return live, nil
}
