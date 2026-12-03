package identity

import (
	"bytes"
	"context"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// PutRevokeBoundaries signs the pending revoke again with the heads of the logs the revoked device wrote.
type PutRevokeBoundaries struct {
	links      linkHold
	revocation revocation
}

// NewPutRevokeBoundaries returns the use case that signs the pending revoke again with its boundaries.
func NewPutRevokeBoundaries(d Deps) *PutRevokeBoundaries {
	return &PutRevokeBoundaries{links: d.progress.links, revocation: d.getRevocation()}
}

// Execute signs the pending revoke of the device again with the boundaries and returns the chain to publish, which replaces the
// pending one. It returns ErrNoPendingRevoke when no revoke of the device waits for the server.
func (u *PutRevokeBoundaries) Execute(ctx context.Context, device []byte, boundaries []identitylib.LogPosition) ([]byte, error) {
	store, release := u.links.hold()
	defer release()
	pending := store.revoke
	if pending == nil || !bytes.Equal(pending.device, device) {
		return nil, identitydomain.ErrNoPendingRevoke
	}
	state, err := u.revocation.records.readState(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := state.OpenAccountKeys()
	if err != nil {
		return nil, err
	}
	chain, err := u.revocation.revokeWith(state, keys, device, boundaries)
	if err != nil {
		return nil, err
	}
	pending.chain = chain
	store.bumpLocked()
	return chain.Bytes(), nil
}
