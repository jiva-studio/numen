package catalog

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

type entryInput struct {
	vaultID    []byte
	isCreating bool
	body       vaultlink.CatalogBody
}

func (r reader) appendEntry(ctx context.Context, in entryInput) error {
	for range maxTries {
		entries, err := r.read(ctx)
		if err != nil {
			return err
		}
		entry, err := r.newEntry(ctx, entries, in)
		if err != nil {
			return err
		}
		committed, err := r.deps.Catalog.AppendEntry(ctx, entry)
		if err != nil {
			return err
		}
		if committed {
			return r.keep(ctx, append(entries, entry))
		}
	}
	return ErrCatalogBusy
}

func (r reader) newEntry(ctx context.Context, entries []*vaultlink.CatalogEntry, in entryInput) (*vaultlink.CatalogEntry, error) {
	public, err := r.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	entry := &vaultlink.CatalogEntry{
		Version: uint64(len(entries)) + 1, VaultID: in.vaultID, IsCreatingVault: in.isCreating, AuthorKey: public.DeviceSignKey,
		PrevHash: nil, Signature: nil, EncryptedBody: nil, StoredBytes: nil,
	}
	if last := len(entries) - 1; last >= 0 {
		previous := r.deps.Format.GetEntryID(entries[last])
		entry.PrevHash = previous[:]
	}
	plain, err := in.body.Encode()
	if err != nil {
		return nil, err
	}
	if entry.EncryptedBody, err = r.deps.Crypto.SealData(ctx, vaultlink.GetCatalogContext(in.vaultID, entry.Version), plain); err != nil {
		return nil, fmt.Errorf("seal the body of a catalog entry: %w", err)
	}
	if entry.Signature, err = r.deps.Identity.SignAsDevice(ctx, r.deps.Format.GetEntryMessage(entry)); err != nil {
		return nil, err
	}
	return entry, nil
}
