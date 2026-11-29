package catalog

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

func (r reader) keep(ctx context.Context, entries []*vaultlink.CatalogEntry) error {
	server := restore.Journal{Kind: restore.KindCatalog, Entries: make([][]byte, len(entries))}
	for i, entry := range entries {
		raw, err := r.deps.Format.EncodeEntry(entry)
		if err != nil {
			return err
		}
		server.Entries[i] = raw
	}
	cache, err := r.deps.Journals.ReadJournal(ctx, restore.KindCatalog)
	if err != nil {
		return err
	}
	if restore.CompareJournals(cache, server) != restore.ServerAhead {
		return nil
	}
	return r.deps.Journals.WriteJournal(ctx, server)
}
