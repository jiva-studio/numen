package devicelink

import (
	"bytes"
	"context"
	"fmt"
	"io"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

const maxRevokeAttempts = 3

// revocation signs the chain that revokes a device and goes on with it when the server answers. A revoke signed again on a newer chain
// carries no boundaries and no answers: the plugins that keep logs answer again before the next publish. A revoke that ends without
// the server taking it keeps its reason for the list of devices.
type revocation struct {
	record IdentityRecord
	clock  Clock
	random io.Reader
}

func (r revocation) signLocked(state identitylib.State, revoke *pendingRevoke, answers map[string]revokeAnswer) error {
	keys, err := state.OpenAccountKeys()
	if err != nil {
		return err
	}
	chain, _, err := state.Chain.RevokeDevice(state.Record.Device, keys, revoke.device, mergeBoundaries(answers), r.random, r.clock.Now())
	if err != nil {
		return err
	}
	revoke.chain, revoke.base, revoke.answers = chain, state.Chain.Bytes(), answers
	return nil
}

func (r revocation) prepareNextLocked(ctx context.Context, store *revokeStore) (*pendingRevoke, error) {
	if len(store.removals.pending) == 0 {
		return nil, nil
	}
	state, err := r.record.ReadState(ctx)
	if err != nil {
		return nil, err
	}
	store.settleLocked(state)
	next := store.removals.getNext()
	if next == nil || bytes.Equal(next.base, state.Chain.Bytes()) {
		return next, nil
	}
	if next.base != nil {
		next.endHold()
	}
	return next, r.signLocked(state, next, nil)
}

func (r revocation) answerLocked(ctx context.Context, store *revokeStore, offer revokeOffer, accepted bool, latest []byte) error {
	pending := store.removals.find(offer.device)
	if pending == nil {
		// A chain adopted while the server answered already ended the revoke.
		return nil
	}
	state, err := r.record.ReadState(ctx)
	if err != nil {
		return err
	}
	if accepted {
		next, err := r.record.AdoptChain(ctx, state, offer.chain)
		if err != nil {
			return err
		}
		store.settleLocked(next)
		return nil
	}
	head, err := identitylib.ParseChain(latest)
	if err != nil {
		return fmt.Errorf("the chain of the server does not parse: %w", err)
	}
	isRaced := head.IsSignedSince(state.Chain, pending.device)
	next, err := r.record.AdoptChain(ctx, state, head)
	if err != nil {
		store.failLocked(pending.device, err.Error())
		return err
	}
	if isRaced || pending.attempts >= maxRevokeAttempts {
		store.failLocked(pending.device, identitydomain.ErrRevokeRaced.Error())
		return identitydomain.ErrRevokeRaced
	}
	return r.repeatLocked(store, next, pending)
}

func (r revocation) repeatLocked(store *revokeStore, state identitylib.State, pending *pendingRevoke) error {
	store.settleLocked(state)
	if store.removals.find(pending.device) == nil {
		return nil
	}
	pending.endHold()
	pending.attempts++
	store.notifyLocked()
	return r.signLocked(state, pending, nil)
}
