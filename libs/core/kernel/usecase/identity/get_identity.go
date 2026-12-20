package identity

import (
	"context"
	"errors"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

type GetIdentity struct {
	records  records
	restores restoreReader
	backup   BackupSource
	changes  changeSource
}

// NewGetIdentity returns the use case that reads the identity of this device and reports its changes.
func NewGetIdentity(d Deps) *GetIdentity {
	return &GetIdentity{records: d.records, restores: d.progress.pending, backup: d.backup, changes: d.progress.changes}
}

// Execute returns the identity of this device, or identity.ErrNoIdentity when the key store holds no
// record, no chain file, a record that does not parse or a device that is not in its chain: none of them can be used, and a new
// identity, a restore or a link replaces it. When this device holds none because a restore was refused, the
// error is the refusal of the restore (identity.ErrChainOutdated). The backup state is the one of the backup source.
func (u *GetIdentity) Execute(ctx context.Context) (identitydomain.Identity, error) {
	state, err := u.records.readState(ctx)
	if err != nil {
		if refusal := u.restores.readRefusal(ctx); refusal != nil && errors.Is(err, identitydomain.ErrNoIdentity) {
			return identitydomain.Identity{}, refusal
		}
		return identitydomain.Identity{}, err
	}
	found, err := toIdentity(state)
	if errors.Is(err, identitylib.ErrMalformed) {
		return identitydomain.Identity{}, fmt.Errorf("%w: %w", identitydomain.ErrNoIdentity, err)
	}
	if err != nil {
		return identitydomain.Identity{}, err
	}
	if found.IsBackedUp, err = u.backup.IsBackedUp(ctx, state); err != nil {
		return identitydomain.Identity{}, err
	}
	return found, nil
}

// Watch calls changed once at the start and again after each change of the identity of this device, until ctx ends or
// changed fails: the record is written or deleted, as when a chain that removes this device is adopted, or the restore
// in progress changes. One call after changed returns covers every change made while it ran.
func (u *GetIdentity) Watch(ctx context.Context, changed func() error) error {
	pending := make(chan struct{}, 1)
	stop := u.changes.watch(func() {
		select {
		case pending <- struct{}{}:
		default:
		}
	})
	defer stop()
	if err := changed(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-pending:
			if err := changed(); err != nil {
				return err
			}
		}
	}
}
