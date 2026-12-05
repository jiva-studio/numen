// Package dropunsynced takes the files a vault lists and does not hold off its list when the sync knows nothing of them.
package dropunsynced

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the use case needs.
type Deps struct {
	Host    ports.Host
	Records ports.Records
	Locker  ports.VaultLocker
}

// DropUnsynced removes the entries of the files that a vault lists and does not hold, and that no record of the sync
// stands behind: nothing can fetch them.
type DropUnsynced struct{ deps Deps }

// NewDropUnsynced returns the use case over the dependencies.
func NewDropUnsynced(deps Deps) *DropUnsynced { return &DropUnsynced{deps: deps} }

// Execute goes over every vault of the installation, one at a time under the lock of the vault. A vault the sync does
// not know has no record, so every entry of it goes. The files the vaults hold are not touched.
func (u *DropUnsynced) Execute(ctx context.Context) error {
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, vault := range vaults {
		if err := u.dropVault(ctx, vault.ID); err != nil {
			failed = append(failed, fmt.Errorf("vault %s: %w", vault.ID, err))
		}
	}
	return errors.Join(failed...)
}

func (u *DropUnsynced) dropVault(ctx context.Context, id domain.VaultID) error {
	unlock, err := u.deps.Locker.LockVault(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	listed, err := u.deps.Host.GetAbsent(id).ListAbsentFiles(ctx)
	if err != nil || len(listed) == 0 {
		return err
	}
	records, err := u.deps.Records.ReadRecords(ctx, id)
	if err != nil {
		return err
	}
	synced := make(map[string]bool, len(records))
	for _, record := range records {
		synced[record.Path] = true
	}
	for _, file := range listed {
		if synced[file.Path] {
			continue
		}
		if err := u.drop(ctx, id, file.Path); err != nil {
			return err
		}
	}
	return nil
}

func (u *DropUnsynced) drop(ctx context.Context, id domain.VaultID, path string) error {
	_, err := u.deps.Host.GetFiles(id).StatFile(ctx, path)
	if err == nil {
		return nil
	}
	if !errors.Is(err, host.ErrFileAbsent) && !errors.Is(err, host.ErrNotExist) {
		return err
	}
	if _, err := u.deps.Host.GetTransfers(id).RemoveFile(ctx, path, nil); err != nil && !errors.Is(err, host.ErrNotExist) {
		return fmt.Errorf("remove the absent file %s: %w", path, err)
	}
	return nil
}
