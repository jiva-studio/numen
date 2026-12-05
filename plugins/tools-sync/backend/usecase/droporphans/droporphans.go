// Package droporphans takes the files a vault lists and does not hold off its list when the sync has no record of them.
package droporphans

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

// DropOrphans removes the entries of the files that a vault lists and does not hold, and that the sync has no record
// of: nothing can fetch them.
type DropOrphans struct{ deps Deps }

// NewDropOrphans returns the use case over the dependencies.
func NewDropOrphans(deps Deps) *DropOrphans { return &DropOrphans{deps: deps} }

// Execute goes over every vault of the installation, one at a time under the lock of the vault. A vault the sync does
// not know has no record, so every entry of it goes. The files the vaults hold are not touched.
func (u *DropOrphans) Execute(ctx context.Context) error {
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

func (u *DropOrphans) dropVault(ctx context.Context, id domain.VaultID) error {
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
	recorded := make(map[string]bool, len(records))
	for _, record := range records {
		recorded[record.Path] = true
	}
	for _, file := range listed {
		if recorded[file.Path] {
			continue
		}
		if err := u.drop(ctx, id, file.Path); err != nil {
			return err
		}
	}
	return nil
}

func (u *DropOrphans) drop(ctx context.Context, id domain.VaultID, path string) error {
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

// Loop drops the orphans once when the session starts, then waits for the session to end.
type Loop struct {
	drop *DropOrphans
	warn func(message string, err error)
}

// NewLoop returns the loop over the use case; warn gets a failure of the drop.
func NewLoop(drop *DropOrphans, warn func(message string, err error)) *Loop {
	return &Loop{drop: drop, warn: warn}
}

// Execute runs until ctx ends and returns its error.
func (l *Loop) Execute(ctx context.Context) error {
	if err := l.drop.Execute(ctx); err != nil && ctx.Err() == nil {
		l.warn("Numen Sync could not drop the listed files it has no record of", err)
	}
	<-ctx.Done()
	return ctx.Err()
}
