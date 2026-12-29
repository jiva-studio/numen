// Package declared keeps which declared files of the service folder of a vault sync.
package declared

import (
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Deps are what the use case needs.
type Deps struct {
	Data    ports.Data
	Host    ports.Host
	Records ports.Records
}

// ActivateEntries records which declared entries of a vault sync.
type ActivateEntries struct{ deps Deps }

// NewActivateEntries returns the use case over the dependencies.
func NewActivateEntries(deps Deps) *ActivateEntries { return &ActivateEntries{deps: deps} }

// Execute returns the declared entries of the vault, and whether the vault is to be listed again for them. For an
// entry the last pull did not find, it drops the records of the files that are not there, so they are downloaded and
// not sent as removed, and marks the vault to be listed again.
func (u *ActivateEntries) Execute(ctx context.Context, id domain.VaultID) (transfer.MaskSet, bool, error) {
	entries, err := u.deps.Data.ListVaultData(ctx, id)
	if err != nil {
		return nil, false, err
	}
	var masks transfer.MaskSet
	for _, entry := range entries {
		masks = append(masks, entry.Mask)
	}
	slices.Sort(masks)
	kept, err := u.deps.Data.ReadDataEntries(ctx, id)
	if err != nil || slices.Equal(masks, kept.Masks) {
		return masks, kept.IsListingNeeded, err
	}
	added := transfer.MaskSet(slices.DeleteFunc(slices.Clone(masks), func(mask string) bool { return slices.Contains(kept.Masks, mask) }))
	if len(added) > 0 {
		if err := u.dropMissing(ctx, id, added); err != nil {
			return nil, false, err
		}
		kept.IsListingNeeded = true
	}
	kept.Masks = masks
	return masks, kept.IsListingNeeded, u.deps.Data.WriteDataEntries(ctx, id, kept)
}

// FinishListing keeps that the vault was listed again.
func (u *ActivateEntries) FinishListing(ctx context.Context, id domain.VaultID) error {
	kept, err := u.deps.Data.ReadDataEntries(ctx, id)
	if err != nil {
		return err
	}
	kept.IsListingNeeded = false
	return u.deps.Data.WriteDataEntries(ctx, id, kept)
}

func (u *ActivateEntries) dropMissing(ctx context.Context, id domain.VaultID, added transfer.MaskSet) error {
	records, err := u.deps.Records.ReadRecords(ctx, id)
	if err != nil {
		return err
	}
	kept := make([]transfer.FileRecord, 0, len(records))
	for _, record := range records {
		if added.IsDeclared(record.Path) {
			_, err := u.deps.Host.GetFiles(id).StatFile(ctx, record.Path)
			if errors.Is(err, host.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
		}
		kept = append(kept, record)
	}
	if len(kept) == len(records) {
		return nil
	}
	return u.deps.Records.WriteRecords(ctx, id, kept)
}
