package flashcards

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// LogChanges finds the answers another device or another window added to the logs of the vaults.
type LogChanges struct {
	stores     ports.LogStores
	runs       *RunRegistry
	listVaults func(context.Context) ([]domain.Vault, error)
	known      map[domain.VaultID][]ports.Entry
}

// NewLogChanges compares the logs of the vaults listVaults returns. The runs opened in runs are left out.
func NewLogChanges(
	stores ports.LogStores, runs *RunRegistry, listVaults func(context.Context) ([]domain.Vault, error),
) *LogChanges {
	return &LogChanges{stores: stores, runs: runs, listVaults: listVaults, known: map[domain.VaultID][]ports.Entry{}}
}

// HasNew reports whether the log of a vault changed since the last call. A vault seen for the first time, and one that
// cannot be listed, has no changes.
func (c *LogChanges) HasNew(ctx context.Context) bool {
	vaults, err := c.listVaults(ctx)
	if err != nil {
		return false
	}
	hasNew := false
	for _, v := range vaults {
		files, err := Log{Stores: c.stores, Entropy: nil, Format: nil}.GetLogFiles(ctx, v)
		if err != nil {
			continue
		}
		files = slices.DeleteFunc(files, func(file ports.Entry) bool { return c.runs.isOpenedHere(file.Run) })
		known, isKnown := c.known[v.ID]
		hasNew = hasNew || isKnown && !slices.Equal(files, known)
		c.known[v.ID] = files
	}
	return hasNew
}
