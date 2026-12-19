package identity

import (
	"context"
	"errors"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// unsavedReplace removes an identity whose backup is not made, so that a restore can take its place.
type unsavedReplace struct {
	isOn    bool
	records records
	backup  BackupSource
	gate    CreateGate
}

func (r unsavedReplace) deleteUnsaved(ctx context.Context) error {
	if !r.isOn {
		return nil
	}
	release, err := r.gate.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	state, err := r.records.readState(ctx)
	if errors.Is(err, identitydomain.ErrNoIdentity) {
		return nil
	}
	if err != nil {
		return err
	}
	isBackedUp, err := r.backup.IsBackedUp(ctx, state)
	if err != nil {
		return err
	}
	if isBackedUp {
		return identitydomain.ErrIdentityExists
	}
	if err := r.records.keys.DeleteKey(ctx, keyName); err != nil && !isNoKey(err) {
		return err
	}
	return r.records.chains.Delete(ctx)
}

func (d Deps) getUnsavedReplace() unsavedReplace {
	return unsavedReplace{isOn: true, records: d.records, backup: d.backup, gate: d.createLock}
}
