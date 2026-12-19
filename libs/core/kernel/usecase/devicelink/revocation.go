package devicelink

import (
	"context"
	"fmt"
	"io"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

const maxRevokeAttempts = 3

// revocation makes the chain that revokes a device and goes on with it when the server answers. A revoke rebuilt on a newer chain
// carries no boundaries and no answers: the plugins that keep logs answer again before the next publish. A revoke that ends without
// the server taking it keeps its reason for the list of devices.
type revocation struct {
	record IdentityRecord
	clock  Clock
	random io.Reader
}

func (r revocation) makeChain(state identitylib.State, device []byte) (identitylib.Chain, error) {
	keys, err := state.OpenAccountKeys()
	if err != nil {
		return identitylib.Chain{}, err
	}
	return r.revokeWith(state, keys, device, nil)
}

func (r revocation) revokeWith(
	state identitylib.State, keys identitylib.AccountKeys, device []byte, boundaries []identitylib.LogPosition,
) (identitylib.Chain, error) {
	chain, _, err := state.Chain.RevokeDevice(state.Record.Device, keys, device, boundaries, r.random, r.clock.Now())
	return chain, err
}

func (r revocation) answerLocked(ctx context.Context, store *revokeStore, accepted bool, latest []byte) error {
	pending := store.revoke
	state, err := r.record.ReadState(ctx)
	if err != nil {
		return err
	}
	if accepted {
		store.revoke = nil
		_, err := r.record.AdoptChain(ctx, state, pending.chain)
		return err
	}
	head, err := identitylib.ParseChain(latest)
	if err != nil {
		return fmt.Errorf("the chain of the server does not parse: %w", err)
	}
	isRaced := head.IsSignedSince(state.Chain, pending.device)
	next, err := r.record.AdoptChain(ctx, state, head)
	if err != nil {
		store.failRevokeLocked(err.Error())
		return err
	}
	if isRaced || pending.attempts >= maxRevokeAttempts {
		store.failRevokeLocked(identitydomain.ErrRevokeRaced.Error())
		return identitydomain.ErrRevokeRaced
	}
	return r.rebuildLocked(store, next, pending)
}

func (r revocation) rebuildLocked(store *revokeStore, state identitylib.State, pending *pendingRevoke) error {
	keys, err := state.OpenAccountKeys()
	if err != nil {
		return err
	}
	chain, isRevoked := r.revokeAgain(state, keys, pending.device)
	if !isRevoked {
		store.revoke = nil
		return nil
	}
	pending.chain, pending.answers = chain, nil
	pending.endHold()
	pending.attempts++
	store.notifyLocked()
	return nil
}

func (r revocation) revokeAgain(state identitylib.State, keys identitylib.AccountKeys, device []byte) (identitylib.Chain, bool) {
	chain, err := r.revokeWith(state, keys, device, nil)
	return chain, err == nil
}
