// Package syncchoice records that the person chose Numen Sync on this device, and reports whether this device may call the
// sync server: an identity that did not choose Numen Sync opens no account there.
package syncchoice

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const sendTimeout = 30 * time.Second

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

// RestoredChoices records the choice of a device that a restore from the recovery words added to an account.
type RestoredChoices interface {
	// ChooseRestored records the choice for the account the first time it is called for the device, and nothing after that.
	ChooseRestored(ctx context.Context, account string, deviceSignKey []byte) error
}

// GetDeps are what GetChoice reads. Host and Links are optional: without them no linked vault counts as the choice. Restored
// is optional: without it no restored identity counts as the choice. Keeper is optional: it receives the request to keep the
// backend running while the choice holds, and Warn logs a failed request.
type GetDeps struct {
	Identity ports.Identity
	Choice   ports.SyncChoice
	Restored RestoredChoices
	Host     ports.Host
	Links    ports.Links
	Keeper   ports.ProcessKeeper
	Warn     func(message string, err error)
}

// GetChoice reports whether this device may call the sync server, and has the host keep the backend running while it
// may: the backend of a device that did not choose Numen Sync runs only while it is used.
type GetChoice struct {
	deps      GetDeps
	turn      chan struct{}
	confirmed atomic.Pointer[bool]
}

// NewGetChoice returns the use case over the dependencies.
func NewGetChoice(deps GetDeps) *GetChoice {
	return &GetChoice{deps: deps, turn: make(chan struct{}, 1), confirmed: atomic.Pointer[bool]{}}
}

// Execute reports whether the identity of this device chose Numen Sync at the server, or a vault of this device is linked to the
// server. A restore from the recovery words that added this device to an account that exists is recorded as the choice at the server
// of the first read after it, once: a choice cleared later stays cleared, and another server needs a choice of its own.
// It tells the keeper when the answer differs from the last it took. A device with no identity gets session.ErrNoIdentity.
func (u *GetChoice) Execute(ctx context.Context) (bool, error) {
	isChosen, err := u.readChoice(ctx)
	if err != nil || u.deps.Keeper == nil || isSame(u.confirmed.Load(), isChosen) {
		return isChosen, err
	}
	if err := u.sendLatest(ctx); err != nil && u.deps.Warn != nil {
		u.deps.Warn("tell the host whether to keep Numen Sync running", err)
	}
	return isChosen, nil
}

func (u *GetChoice) sendLatest(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	select {
	case u.turn <- struct{}{}:
		defer func() { <-u.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}
	before := u.confirmed.Swap(nil)
	isChosen, err := u.readChoice(ctx)
	if err != nil || isSame(before, isChosen) {
		u.confirmed.Store(before)
		return err
	}
	if err := u.deps.Keeper.Keep(ctx, isChosen); err != nil {
		return err
	}
	u.confirmed.Store(&isChosen)
	return nil
}

func isSame(confirmed *bool, isChosen bool) bool { return confirmed != nil && *confirmed == isChosen }

func (u *GetChoice) readChoice(ctx context.Context) (bool, error) {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return false, err
	}
	if err := u.recordRestore(ctx, public); err != nil {
		return false, err
	}
	isChosen, err := u.deps.Choice.IsChosen(ctx, public.AccountFingerprint)
	if err != nil || isChosen {
		return isChosen, err
	}
	if u.deps.Host == nil || u.deps.Links == nil {
		return false, nil
	}
	return u.hasLinkedVault(ctx)
}

func (u *GetChoice) recordRestore(ctx context.Context, public session.Identity) error {
	if u.deps.Restored == nil {
		return nil
	}
	chain, err := identity.ParseChain(public.Chain)
	if err != nil {
		return fmt.Errorf("read the devices of the identity: %w", err)
	}
	if !chain.GetRoster().IsAddedByRestore(public.DeviceSignKey) {
		return nil
	}
	return u.deps.Restored.ChooseRestored(ctx, public.AccountFingerprint, public.DeviceSignKey)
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
