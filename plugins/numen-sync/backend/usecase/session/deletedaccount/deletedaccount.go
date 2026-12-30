// Package deletedaccount forgets what this device keeps of an account the person deleted, from this device or another:
// the links of its vaults to the sync server and the choice of Numen Sync. The notes in the vaults stay.
package deletedaccount

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// ItemKey is the key of the health item that says the account was deleted.
const ItemKey = "account-deleted"

const itemText = "health.accountDeleted"

// Identity is the identity of this device.
type Identity interface {
	GetPublicIdentity(ctx context.Context) (session.Identity, error)
}

// Vaults lists the vaults of this device.
type Vaults interface {
	GetVaults(ctx context.Context) ([]domain.Vault, error)
}

// Links keeps the link of each vault to the sync server.
type Links interface {
	LockVault(ctx context.Context, id domain.VaultID) (func(), error)
	ReadLink(ctx context.Context, id domain.VaultID) (vaultlink.Link, error)
	ForgetVault(ctx context.Context, id domain.VaultID) error
}

// VaultErrors clears the errors the sync raised for a vault, so a vault that no longer syncs shows none.
type VaultErrors interface {
	ClearVault(ctx context.Context, id domain.VaultID) error
}

// Deps are what Forget needs.
type Deps struct {
	Identity Identity
	Vaults   Vaults
	Links    Links
	Choice   ports.SyncChoice
	Health   ports.Health
	Errors   VaultErrors
}

// Forget forgets the account of this device after the sign-in server refused its sign-in because the account was deleted.
type Forget struct {
	deps Deps

	mu       sync.Mutex
	isRaised bool
}

// NewForget returns the use case over the dependencies.
func NewForget(deps Deps) *Forget {
	return &Forget{deps: deps, mu: sync.Mutex{}, isRaised: false}
}

// Execute tells the person that the account was deleted, forgets the link of every vault linked to this sync server and
// then the choice of Numen Sync, so the device signs in no more. After a restore of the identity on this device the choice stays
// as a new one, so the next sign-in opens the account again. A link it cannot forget keeps the choice and is
// returned, so the next refusal tries again. A device with no identity gets session.ErrNoIdentity.
func (u *Forget) Execute(ctx context.Context) error {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	if err := u.deps.Health.Report(ctx, health.Item{Key: ItemKey, Severity: health.Warning, Text: itemText, Detail: "", Action: nil}); err != nil {
		return fmt.Errorf("say that the account was deleted: %w", err)
	}
	u.setRaised(true)
	if err := u.forgetLinks(ctx); err != nil {
		return err
	}
	if err := u.deps.Choice.ForgetDeleted(ctx, public.AccountFingerprint, public.DeviceSignKey); err != nil {
		return fmt.Errorf("forget the choice of Numen Sync: %w", err)
	}
	return nil
}

// ClearItem takes away the item Execute raised, as after a sign-in to the account that succeeds. It does nothing where
// Execute raised none.
func (u *Forget) ClearItem(ctx context.Context) {
	if !u.isItemRaised() {
		return
	}
	if u.deps.Health.Clear(ctx, ItemKey) == nil {
		u.setRaised(false)
	}
}

func (u *Forget) forgetLinks(ctx context.Context) error {
	vaults, err := u.deps.Vaults.GetVaults(ctx)
	if err != nil {
		return fmt.Errorf("list the vaults: %w", err)
	}
	var failed []error
	for _, vault := range vaults {
		if err := u.forgetLink(ctx, vault.ID); err != nil {
			failed = append(failed, fmt.Errorf("forget the link of the vault %s: %w", vault.ID, err))
		}
	}
	return errors.Join(failed...)
}

func (u *Forget) forgetLink(ctx context.Context, id domain.VaultID) error {
	unlock, err := u.deps.Links.LockVault(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = u.deps.Links.ReadLink(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := u.deps.Links.ForgetVault(ctx, id); err != nil {
		return err
	}
	return u.deps.Errors.ClearVault(ctx, id)
}

func (u *Forget) setRaised(isRaised bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.isRaised = isRaised
}

func (u *Forget) isItemRaised() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.isRaised
}
