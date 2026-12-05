package cataloglog

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

func (l *Log) keep(ctx context.Context, entries []*vaultlink.CatalogEntry) error {
	server := restore.Journal{Kind: restore.KindCatalog, Entries: make([][]byte, len(entries))}
	for i, entry := range entries {
		raw, err := l.deps.Format.EncodeEntry(entry)
		if err != nil {
			return err
		}
		server.Entries[i] = raw
	}
	cache, err := l.deps.Journals.ReadJournal(ctx, restore.KindCatalog)
	if err != nil {
		return err
	}
	if restore.CompareJournals(cache, server) != restore.ServerAhead {
		return nil
	}
	return l.deps.Journals.WriteJournal(ctx, server)
}
