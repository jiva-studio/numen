// Package open readies a synced vault of this device for a pass: it registers again a vault whose key another
// identity sealed, gives the synced vault the name of the local one, and reads the trusted authors and the shares.
package open

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Registrar registers a vault as a new synced vault with a fresh key.
type Registrar interface {
	Execute(ctx context.Context, id domain.VaultID) error
}

// Renamer gives the synced vault the name of its local vault, and reports whether it did.
type Renamer interface {
	Execute(ctx context.Context, id domain.VaultID) (bool, error)
}

// SharesReader reads the shares of a vault.
type SharesReader interface {
	Execute(ctx context.Context, id domain.VaultID) ([]share.Root, error)
}

// Warnings warns that a vault synced with another identity is synced again with this one.
type Warnings interface {
	RaiseOtherIdentity(ctx context.Context, id domain.VaultID) error
}

// Deps are what readying a vault needs.
type Deps struct {
	Crypto   ports.Crypto
	Forget   ports.Forgetter
	Register Registrar
	Rename   Renamer
	Identity ports.Identity
	Chain    ports.Chain
	Notes    ports.NoteHost
	Shares   SharesReader
	Warnings Warnings
}

// OpenVault readies a synced vault of this device for a pass.
type OpenVault struct {
	deps Deps
}

// NewOpenVault returns the use case over the dependencies.
func NewOpenVault(deps Deps) *OpenVault {
	return &OpenVault{deps: deps}
}

// Execute readies the vault of the link and reports whether the pass goes on. A vault whose key another identity
// sealed is registered again with a fresh key and warned of, and the pass ends there.
func (u *OpenVault) Execute(ctx context.Context, id domain.VaultID, link vaultlink.Link) (ports.OpenedVault, bool, error) {
	var opened ports.OpenedVault
	if isForeign, err := u.isForeign(ctx, link); isForeign || err != nil {
		return opened, false, u.dropForeign(ctx, id, isForeign, err)
	}
	if _, err := u.deps.Rename.Execute(ctx, id); err != nil {
		return opened, false, err
	}
	authors, err := u.getAuthors(ctx)
	if err != nil {
		return opened, false, err
	}
	if _, err := u.deps.Notes.GetNotes(id).EnsureIndexed(ctx); err != nil {
		return opened, false, err
	}
	shares, err := u.deps.Shares.Execute(ctx, id)
	if err != nil {
		return opened, false, err
	}
	return ports.OpenedVault{Authors: authors, Shares: shares}, true, nil
}

func (u *OpenVault) isForeign(ctx context.Context, link vaultlink.Link) (bool, error) {
	if isForeign, err := ports.IsKeyForeign(ctx, u.deps.Crypto, link); !isForeign || err != nil {
		return false, err
	}
	// A restored identity has other keys until it joins the chain of its account. A call to the server waits for the join.
	if _, err := u.deps.Chain.GetAccountChain(ctx); err != nil {
		return false, err
	}
	return ports.IsKeyForeign(ctx, u.deps.Crypto, link)
}

func (u *OpenVault) getAuthors(ctx context.Context) (trust.Authors, error) {
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	stored, err := u.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	return trust.NewAuthors(own.Chain, stored)
}

func (u *OpenVault) dropForeign(ctx context.Context, id domain.VaultID, isForeign bool, err error) error {
	if !isForeign {
		return err
	}
	if err := u.deps.Forget.ForgetVault(ctx, id); err != nil {
		return err
	}
	if err := u.deps.Register.Execute(ctx, id); err != nil {
		return err
	}
	return u.deps.Warnings.RaiseOtherIdentity(ctx, id)
}
