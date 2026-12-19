package identity

import (
	"context"
	"errors"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// GetOrCreateIdentity returns the identity of this device and creates one, without showing its words, where there is
// none. It is the only use case that creates an identity no person asked for.
type GetOrCreateIdentity struct {
	records  records
	builder  stateBuilder
	created  wordsHold
	restores restoreHold
	gate     CreateGate
}

// NewGetOrCreateIdentity returns the use case that returns or creates the identity of this device.
func NewGetOrCreateIdentity(d Deps) *GetOrCreateIdentity {
	return &GetOrCreateIdentity{records: d.records, builder: d.getBuilder(), created: d.progress.created, restores: d.progress.restores, gate: d.records.gate}
}

// Execute returns the identity this device holds. Where it holds none, it creates one under the creation gate, so
// calls at the same time make one identity: of the words GenerateRecoveryWords holds for the create dialog, so that
// the dialog then keeps the same identity, or of new words. The record keeps the words until the backup is made. It
// creates nothing while a restore is pending (identity.ErrRestorePending), and nothing when the key store refuses
// (identity.ErrKeyStore); the next call tries again.
func (u *GetOrCreateIdentity) Execute(ctx context.Context) (identitydomain.Identity, error) {
	found, err := u.read(ctx)
	if !errors.Is(err, identitydomain.ErrNoIdentity) {
		return found, err
	}
	store, releaseRestores := u.restores.hold(ctx)
	defer releaseRestores()
	if store.current != nil && store.current.refusal == nil {
		return identitydomain.Identity{}, identitydomain.ErrRestorePending
	}
	release, err := u.gate.acquire(ctx)
	if err != nil {
		return identitydomain.Identity{}, fmt.Errorf("wait for the creation of the identity: %w", err)
	}
	defer release()
	if found, err := u.read(ctx); !errors.Is(err, identitydomain.ErrNoIdentity) {
		return found, err
	}
	if err := u.records.checkAbsent(ctx); err != nil {
		return identitydomain.Identity{}, err
	}
	recovery, err := u.getWords()
	if err != nil {
		return identitydomain.Identity{}, err
	}
	state, err := buildKeptState(u.builder, recovery)
	if err != nil {
		return identitydomain.Identity{}, err
	}
	if err := u.records.writeNewState(ctx, state.Record, state.Chain); err != nil {
		return identitydomain.Identity{}, err
	}
	return toIdentity(state)
}

func (u *GetOrCreateIdentity) read(ctx context.Context) (identitydomain.Identity, error) {
	state, err := u.records.readState(ctx)
	if err != nil {
		return identitydomain.Identity{}, err
	}
	found, err := toIdentity(state)
	if errors.Is(err, identitylib.ErrMalformed) {
		return identitydomain.Identity{}, fmt.Errorf("%w: %w", identitydomain.ErrNoIdentity, err)
	}
	return found, err
}

func (u *GetOrCreateIdentity) getWords() (identitylib.RecoveryWords, error) {
	if held := u.created.claim(); len(held) > 0 {
		return identitylib.ParseRecoveryWords(held)
	}
	return identitylib.NewRecoveryWords(u.builder.random)
}
