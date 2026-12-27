// Package syncchoice records that the person chose Numen Sync on this device, and reports whether this device may call the
// sync server: an identity that did not choose Numen Sync opens no account there.
package syncchoice

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const tellTimeout = 30 * time.Second

// Deps are what Choose needs. Wake is optional: it starts the sign-in that waits for the choice.
type Deps struct {
	Identity ports.Identity
	Choice   ports.SyncChoice
	Wake     func()
}

// Choose records that the person chose Numen Sync for the identity of this device.
type Choose struct{ deps Deps }

// NewChoose returns the use case over the dependencies.
func NewChoose(deps Deps) *Choose { return &Choose{deps: deps} }

// Execute records the choice and wakes the sign-in when the choice is new: a choice made already wakes nothing, so a
// read that chooses again does not sign in again. A device with no identity gets session.ErrNoIdentity.
func (u *Choose) Execute(ctx context.Context) error {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	isChosen, err := u.deps.Choice.IsChosen(ctx, public.AccountFingerprint)
	if err != nil || isChosen {
		return err
	}
	if err := u.deps.Choice.Choose(ctx, public.AccountFingerprint); err != nil {
		return err
	}
	if u.deps.Wake != nil {
		u.deps.Wake()
	}
	return nil
}

// GetDeps are what GetChoice reads. Host and Links are optional: without them only the recorded choice counts. Keeper
// is optional: it receives the request to keep the backend running while the choice holds, and Warn logs a failed request.
type GetDeps struct {
	Identity ports.Identity
	Choice   ports.SyncChoice
	Host     ports.Host
	Links    ports.Links
	Keeper   ports.ProcessKeeper
	Warn     func(message string, err error)
}

// GetChoice reports whether this device may call the sync server, and has the host keep the backend running while it
// may: the backend of a device that did not choose Numen Sync runs only while it is used.
type GetChoice struct {
	deps GetDeps
	turn chan struct{}
	// told is the answer the keeper took last. It is nil before the first answer, while an answer is being told, and after
	// a failed call, which the host may have taken.
	told atomic.Pointer[bool]
}

// NewGetChoice returns the use case over the dependencies.
func NewGetChoice(deps GetDeps) *GetChoice {
	return &GetChoice{deps: deps, turn: make(chan struct{}, 1), told: atomic.Pointer[bool]{}}
}

// Execute reports whether the identity of this device chose Numen Sync at the server, or a vault of this device is linked
// to the server, and tells the keeper when the answer differs from the last it took. A device with no identity gets
// session.ErrNoIdentity.
func (u *GetChoice) Execute(ctx context.Context) (bool, error) {
	isChosen, err := u.readChoice(ctx)
	if err != nil || u.deps.Keeper == nil || isSame(u.told.Load(), isChosen) {
		return isChosen, err
	}
	if err := u.tell(ctx); err != nil && u.deps.Warn != nil {
		u.deps.Warn("tell the host whether to keep Numen Sync running", err)
	}
	return isChosen, nil
}

// tell reads the choice again and tells it to the keeper, one call at a time, so the answer told last is the one read
// last.
func (u *GetChoice) tell(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, tellTimeout)
	defer cancel()
	select {
	case u.turn <- struct{}{}:
		defer func() { <-u.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}
	before := u.told.Swap(nil)
	isChosen, err := u.readChoice(ctx)
	if err != nil || isSame(before, isChosen) {
		u.told.Store(before)
		return err
	}
	if err := u.deps.Keeper.Keep(ctx, isChosen); err != nil {
		return err
	}
	u.told.Store(&isChosen)
	return nil
}

func isSame(told *bool, isChosen bool) bool { return told != nil && *told == isChosen }

func (u *GetChoice) readChoice(ctx context.Context) (bool, error) {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return false, err
	}
	isChosen, err := u.deps.Choice.IsChosen(ctx, public.AccountFingerprint)
	if err != nil || isChosen || u.deps.Host == nil || u.deps.Links == nil {
		return isChosen, err
	}
	return u.hasLinkedVault(ctx)
}

func (u *GetChoice) hasLinkedVault(ctx context.Context) (bool, error) {
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return false, err
	}
	for _, vault := range vaults {
		_, err := u.deps.Links.ReadLink(ctx, vault.ID)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, vaultlink.ErrNotConnected) && !errors.Is(err, vaultlink.ErrOtherServer) {
			return false, err
		}
	}
	return false, nil
}
