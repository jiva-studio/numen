// Package syncchoice records that the person chose Numen Sync on this device, and reports whether this device may call the
// sync server: an identity that did not choose Numen Sync opens no account there.
package syncchoice

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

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

	mu           sync.Mutex
	reported     *bool
	reads        uint64
	reportedRead uint64
}

// NewGetChoice returns the use case over the dependencies.
func NewGetChoice(deps GetDeps) *GetChoice {
	return &GetChoice{deps: deps, mu: sync.Mutex{}, reported: nil, reads: 0, reportedRead: 0}
}

// Execute reports whether the identity of this device chose Numen Sync at the server, or a vault of this device is linked
// to the server, and tells the keeper each answer that differs from the last it took. The answer of a read that started
// before the read whose answer the keeper took is not told. A device with no identity gets session.ErrNoIdentity.
func (u *GetChoice) Execute(ctx context.Context) (bool, error) {
	read := u.startRead()
	isChosen, err := u.readChoice(ctx)
	if err == nil {
		u.keep(ctx, read, isChosen)
	}
	return isChosen, err
}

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

func (u *GetChoice) startRead() uint64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.reads++
	return u.reads
}

func (u *GetChoice) keep(ctx context.Context, read uint64, isChosen bool) {
	if u.deps.Keeper == nil {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if read < u.reportedRead {
		return
	}
	if u.reported != nil && *u.reported == isChosen {
		u.reportedRead = read
		return
	}
	if err := u.deps.Keeper.Keep(ctx, isChosen); err != nil {
		if u.deps.Warn != nil {
			u.deps.Warn("tell the host whether to keep Numen Sync running", err)
		}
		return
	}
	u.reported = &isChosen
	u.reportedRead = read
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
