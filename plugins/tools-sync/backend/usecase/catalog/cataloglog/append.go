package cataloglog

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

const maxTries = 3

// EntryInput is the entry to append: the synced vault it is about, whether it creates the vault, and its body.
type EntryInput struct {
	VaultID    []byte
	IsCreating bool
	Body       vaultlink.CatalogBody
}

// AppendEntry signs the entry on top of the catalog the server holds and appends it, reading the catalog again
// when another device appended first, and returns ErrCatalogBusy after the last try.
func (l *Log) AppendEntry(ctx context.Context, in EntryInput) error {
	for range maxTries {
		entries, err := l.Read(ctx)
		if err != nil {
			return err
		}
		entry, err := l.newEntry(ctx, entries, in)
		if err != nil {
			return err
		}
		committed, err := l.deps.Catalog.AppendEntry(ctx, entry)
		if err != nil {
			return err
		}
		if committed {
			return l.keep(ctx, append(entries, entry))
		}
	}
	return ErrCatalogBusy
}

func (l *Log) newEntry(ctx context.Context, entries []*vaultlink.CatalogEntry, in EntryInput) (*vaultlink.CatalogEntry, error) {
	public, err := l.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	entry := &vaultlink.CatalogEntry{
		Version: uint64(len(entries)) + 1, VaultID: in.VaultID, IsCreatingVault: in.IsCreating, AuthorKey: public.DeviceSignKey,
		PrevHash: nil, Signature: nil, EncryptedBody: nil, StoredBytes: nil,
	}
	if last := len(entries) - 1; last >= 0 {
		previous := l.deps.Format.GetEntryID(entries[last])
		entry.PrevHash = previous[:]
	}
	plain, err := in.Body.Encode()
	if err != nil {
		return nil, err
	}
	if entry.EncryptedBody, err = l.deps.Crypto.SealData(ctx, vaultlink.GetCatalogContext(in.VaultID, entry.Version), plain); err != nil {
		return nil, fmt.Errorf("seal the body of a catalog entry: %w", err)
	}
	if entry.Signature, err = l.deps.Identity.SignAsDevice(ctx, l.deps.Format.GetEntryMessage(entry)); err != nil {
		return nil, err
	}
	return entry, nil
}
