package identity

import (
	"context"
	"errors"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// StoredIdentity is the identity this device keeps, as the scenarios that extend its chain read and change it: the
// link of a device and the revoke of one.
type StoredIdentity struct {
	open func() (Deps, error)
}

// NewStoredIdentity returns the identity kept in the stores of d.
func NewStoredIdentity(d Deps) *StoredIdentity {
	return &StoredIdentity{open: func() (Deps, error) { return d, nil }}
}

// NewAccountIdentity returns the identity kept in the stores the account reads at each call.
func NewAccountIdentity(account *Account) *StoredIdentity {
	return &StoredIdentity{open: account.stores.open}
}

// ReadState returns the record and the chain of this device, or identity.ErrNoIdentity when it holds none that can be used.
func (s *StoredIdentity) ReadState(ctx context.Context) (identitylib.State, error) {
	d, err := s.open()
	if err != nil {
		return identitylib.State{}, err
	}
	return d.records.readState(ctx)
}

// ReadIdentity returns the identity of this device as the person sees it, or identity.ErrNoIdentity.
func (s *StoredIdentity) ReadIdentity(ctx context.Context) (identitydomain.Identity, error) {
	state, err := s.ReadState(ctx)
	if err != nil {
		return identitydomain.Identity{}, err
	}
	return toIdentity(state)
}

// CheckReplaceable returns nil when this device holds no identity that can be used or one whose backup is not made, and
// identity.ErrIdentityExists when it holds a backed up one.
func (s *StoredIdentity) CheckReplaceable(ctx context.Context) error {
	d, err := s.open()
	if err != nil {
		return err
	}
	_, err = isUnsavedPresent(ctx, d.records, d.backup)
	return err
}

// AdoptChain keeps chain in place of the chain of state when it extends it, and returns the state it makes
// (identity.ErrInvalidChain otherwise). It writes under the creation gate and keeps the recovery words the record holds then, so a
// backup made since state was read stays; a record of another device since then is identity.ErrInvalidChain. The same chain again writes nothing.
func (s *StoredIdentity) AdoptChain(ctx context.Context, state identitylib.State, chain identitylib.Chain) (identitylib.State, error) {
	d, err := s.open()
	if err != nil {
		return identitylib.State{}, err
	}
	release, err := d.records.gate.acquire(ctx)
	if err != nil {
		return identitylib.State{}, fmt.Errorf("wait for the write of the identity: %w", err)
	}
	defer release()
	return d.records.adoptState(ctx, state, chain)
}

// WriteJoined keeps the record and the chain of this device once it joined an account, in place of an identity whose
// backup is not made (identity.ErrIdentityExists for a backed up one); a failed write puts the chain of that identity back.
// It writes under the creation gate. A chain shorter than one of the account this device has held is
// identity.ErrChainOutdated.
func (s *StoredIdentity) WriteJoined(ctx context.Context, record identitylib.Record, chain identitylib.Chain) error {
	d, err := s.open()
	if err != nil {
		return err
	}
	release, err := d.records.gate.acquire(ctx)
	if err != nil {
		return fmt.Errorf("wait for the write of the identity: %w", err)
	}
	defer release()
	isPresent, err := isUnsavedPresent(ctx, d.records, d.backup)
	if err != nil {
		return err
	}
	if err := checkHighWater(ctx, d.records.keys, chain.Root().Fingerprint().String(), chain.Len()); err != nil {
		return err
	}
	state, err := identitylib.NewState(record, chain)
	if err != nil {
		return err
	}
	if !isPresent {
		return d.records.writeNewState(ctx, state.Record, state.Chain)
	}
	return writeOverUnsaved(ctx, d.records, state)
}

func writeOverUnsaved(ctx context.Context, r records, state identitylib.State) error {
	kept, err := r.chains.Read(ctx)
	if err != nil {
		return err
	}
	if err := r.writeNewState(ctx, state.Record, state.Chain); err != nil {
		return errors.Join(err, r.chains.Write(ctx, kept))
	}
	return nil
}
