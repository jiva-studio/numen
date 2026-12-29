package devicelink

import (
	"context"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// AdoptChain takes a chain the server holds.
type AdoptChain struct {
	revokes revokeHold
	record  IdentityRecord
}

// NewAdoptChain returns the use case that adopts a chain.
func NewAdoptChain(d Deps) *AdoptChain {
	return &AdoptChain{revokes: d.revokes, record: d.record}
}

// Execute takes the chain when it is the chain of this device or a longer one that extends it (identitylib.ErrNotExtension otherwise).
// When the epoch grew the record takes the keys the chain wraps for this device; when the chain revokes this device the record stays as it is
// and the device is revoked. Taking the same chain again changes nothing. Every call ends the wait for a longer chain that
// PutChainStale started, whether the chain is taken or not. A chain that revokes a device ends the pending removal of that device.
func (u *AdoptChain) Execute(ctx context.Context, chainBytes []byte) error {
	store, release := u.revokes.hold(ctx)
	defer release()
	if store.staleLength > 0 {
		store.staleLength = 0
		store.notifyLocked()
	}
	chain, err := identitylib.ParseChain(chainBytes)
	if err != nil {
		return fmt.Errorf("%w: %w", identitydomain.ErrInvalidChain, err)
	}
	state, err := u.record.ReadState(ctx)
	if err != nil {
		return err
	}
	next, err := u.record.AdoptChain(ctx, state, chain)
	if err != nil {
		return err
	}
	store.settleLocked(next)
	return nil
}
