package identity

import (
	"context"
	"errors"
	"slices"
)

type DeleteIdentity struct {
	records  records
	restores restoreHold
	cleanups []func(ctx context.Context) error
}

// NewDeleteIdentity returns the use case that removes the identity of this device.
func NewDeleteIdentity(d Deps) *DeleteIdentity {
	return &DeleteIdentity{records: d.records, restores: d.progress.restores}
}

// WithCleanup returns the use case that also runs cleanup once the identity is removed, to take away what this device
// keeps only for that identity. Every cleanup runs; a failure of one is returned and the identity stays removed.
func (u *DeleteIdentity) WithCleanup(cleanup func(ctx context.Context) error) *DeleteIdentity {
	copied := *u
	copied.cleanups = append(slices.Clone(u.cleanups), cleanup)
	return &copied
}

// Execute removes the record, then the chain file, and drops the pending restore with the secret the key store keeps for it; a missing
// record is not an error. Then it runs the cleanups.
func (u *DeleteIdentity) Execute(ctx context.Context) error {
	if err := u.restores.discard(ctx); err != nil {
		return err
	}
	if err := u.records.keys.DeleteKey(ctx, keyName); err != nil && !isNoKey(err) {
		return err
	}
	if err := u.records.chains.Delete(ctx); err != nil {
		return err
	}
	var failed error
	for _, cleanup := range u.cleanups {
		failed = errors.Join(failed, cleanup(ctx))
	}
	return failed
}
