package identity

import "context"

type DeleteIdentity struct {
	records  records
	restores restoreHold
}

// NewDeleteIdentity returns the use case that removes the identity of this device.
func NewDeleteIdentity(d Deps) *DeleteIdentity {
	return &DeleteIdentity{records: d.records, restores: d.progress.restores}
}

// Execute removes the record, then the chain file, and drops the pending restore with the secret the key store keeps for it; a missing
// record is not an error.
func (u *DeleteIdentity) Execute(ctx context.Context) error {
	if err := u.restores.discard(ctx); err != nil {
		return err
	}
	if err := u.records.keys.DeleteKey(ctx, keyName); err != nil && !isNoKey(err) {
		return err
	}
	return u.records.chains.Delete(ctx)
}
