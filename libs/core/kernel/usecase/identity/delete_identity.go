package identity

import "context"

type DeleteIdentity struct {
	records  records
	restores restoreHold
	cleanup  func(ctx context.Context) error
}

// NewDeleteIdentity returns the use case that removes the identity of this device.
func NewDeleteIdentity(d Deps) *DeleteIdentity {
	return &DeleteIdentity{records: d.records, restores: d.progress.restores}
}

// WithCleanup returns the use case that runs cleanup once the identity is removed, to take away what this device
// keeps only for that identity. A failure of cleanup is returned and the identity stays removed.
func (u *DeleteIdentity) WithCleanup(cleanup func(ctx context.Context) error) *DeleteIdentity {
	copied := *u
	copied.cleanup = cleanup
	return &copied
}

// Execute removes the record, then the chain file, and drops the pending restore with the secret the key store keeps for it; a missing
// record is not an error. Then it runs the cleanup.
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
	if u.cleanup == nil {
		return nil
	}
	return u.cleanup(ctx)
}
