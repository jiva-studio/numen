// Package declared keeps which declared files of the service folder of a vault sync.
package declared

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Deps are what the use case needs.
type Deps struct {
	Data    ports.Data
	Host    ports.Host
	Records ports.Records
	Health  ports.LoggedHealth
}

// ActivateEntries records which declared entries of a vault sync.
type ActivateEntries struct{ deps Deps }

// NewActivateEntries returns the use case over the dependencies.
func NewActivateEntries(deps Deps) *ActivateEntries { return &ActivateEntries{deps: deps} }

// Execute returns the declared entries of the vault that are on, and whether the vault is to be listed again for them. For an
// entry the last pull did not find, or that was turned off since, it drops the records of the files that are not there, so they are downloaded and
// not sent as removed, and marks the vault to be listed again. A vault that cannot be listed keeps the entries of the
// last pull, and an added entry whose files cannot be looked at is left out until the next one.
func (u *ActivateEntries) Execute(ctx context.Context, id domain.VaultID) (transfer.MaskSet, bool, error) {
	entries, listErr := u.deps.Data.ListVaultData(ctx, id)
	if listErr != nil && ctx.Err() != nil {
		return nil, false, listErr
	}
	kept, err := u.deps.Data.ReadDataEntries(ctx, id)
	if err != nil {
		return nil, false, err
	}
	switches, err := u.deps.Data.ReadSwitches(ctx)
	if err != nil {
		return nil, false, err
	}
	if listErr != nil {
		u.deps.Health.Warn("the data of the vault was not listed", listErr)
		return kept.GetSyncingMasks(switches), false, nil
	}
	var masks transfer.MaskSet
	sources := map[string]vaultlink.DataSource{}
	for _, entry := range entries {
		key := vaultlink.DataKey{Owner: entry.Owner, ID: entry.ID}
		if current := switches[key]; !current.IsOff {
			masks = append(masks, entry.Mask)
			sources[entry.Mask] = vaultlink.DataSource{Key: key, Offs: current.Offs}
		}
	}
	slices.Sort(masks)
	if slices.Equal(masks, kept.Masks) && maps.Equal(sources, kept.Sources) {
		return masks, kept.IsListingNeeded, nil
	}
	return u.activate(ctx, id, masks, sources, kept)
}

func (u *ActivateEntries) activate(
	ctx context.Context, id domain.VaultID, masks transfer.MaskSet, sources map[string]vaultlink.DataSource,
	kept vaultlink.DataEntries,
) (transfer.MaskSet, bool, error) {
	added := transfer.MaskSet(slices.DeleteFunc(slices.Clone(masks), func(mask string) bool {
		return transfer.MaskSet(kept.Masks).IsHeld(mask) && kept.Sources[mask].Offs == sources[mask].Offs
	}))
	if len(added) > 0 {
		err := u.dropMissing(ctx, id, added)
		if err != nil && ctx.Err() != nil {
			return nil, false, err
		}
		if err != nil {
			u.deps.Health.Warn("an entry of the data of the vault was not activated", err)
			return slices.DeleteFunc(masks, added.IsHeld), false, nil
		}
		kept.IsListingNeeded = true
	}
	kept.Masks, kept.Sources = masks, sources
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
