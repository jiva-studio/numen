// Package accountdata deletes the data of the account on the sync server and exports what the server holds of it. The
// notes in the vaults of this device stay in every case.
package accountdata

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the use cases need. Deletion is kept by the sign-in. Choice is optional: the deletion clears the choice of
// Numen Sync in it. Vaults and Links are optional together: the deletion forgets the links of the vaults of this device to
// the server, since a linked vault counts as the choice of Numen Sync.
type Deps struct {
	Identity   ports.Identity
	Challenges ports.DeleteChallenges
	Account    ports.AccountData
	Deletion   ports.Deletion
	Choice     ports.SyncChoice
	Vaults     ports.Host
	Links      Links
}

// Links are the links of the vaults of this device. ForgetVault and ReadLink need the lock of the vault.
type Links interface {
	LockVault(ctx context.Context, id domain.VaultID) (func(), error)
	ReadLink(ctx context.Context, id domain.VaultID) (vaultlink.Link, error)
	ForgetVault(ctx context.Context, id domain.VaultID) error
}

// State is whether this device deleted the cloud data of the account.
type State struct {
	Account   string
	IsDeleted bool
}

// ReadState reads what the sign-in knows of the deletion of the account. A device with no identity gets
// session.ErrNoIdentity.
type ReadState struct{ deps Deps }

// NewReadState returns the use case over the dependencies.
func NewReadState(deps Deps) *ReadState { return &ReadState{deps: deps} }

// Execute returns the state of the deletion.
func (u *ReadState) Execute(ctx context.Context) (State, error) {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return State{}, err
	}
	return State{Account: public.AccountFingerprint, IsDeleted: u.deps.Deletion.IsDeleted()}, nil
}

// DeleteCloudData asks the server to delete the account. Nothing restores it.
type DeleteCloudData struct{ deps Deps }

// NewDeleteCloudData returns the use case over the dependencies.
func NewDeleteCloudData(deps Deps) *DeleteCloudData { return &DeleteCloudData{deps: deps} }

// Execute signs the delete challenge of the server with the key of this device, sends it, records that the cloud data is
// deleted, and forgets the links of the vaults of this device to the server, whose vaults are gone, so this device does
// not call the server again until the person chooses Numen Sync again. A device with no identity gets
// session.ErrNoIdentity and the server is not asked.
func (u *DeleteCloudData) Execute(ctx context.Context) error {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	challenge, err := u.deps.Challenges.GetAccountDeleteChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return err
	}
	signature, err := u.deps.Identity.SignAsDevice(ctx, challenge.Message)
	if err != nil {
		return err
	}
	if err := u.deps.Account.DeleteAccount(ctx, challenge.ID, signature); err != nil {
		return err
	}
	u.deps.Deletion.SetDeleted()
	if err := u.forgetLinks(ctx); err != nil {
		return err
	}
	if u.deps.Choice == nil {
		return nil
	}
	return u.deps.Choice.Clear(ctx, public.AccountFingerprint)
}

func (u *DeleteCloudData) forgetLinks(ctx context.Context) error {
	if u.deps.Vaults == nil {
		return nil
	}
	vaults, err := u.deps.Vaults.GetVaults(ctx)
	if err != nil {
		return err
	}
	for _, vault := range vaults {
		if err := u.forgetLink(ctx, vault.ID); err != nil {
			return err
		}
	}
	return nil
}

func (u *DeleteCloudData) forgetLink(ctx context.Context, id domain.VaultID) error {
	unlock, err := u.deps.Links.LockVault(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = u.deps.Links.ReadLink(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) || errors.Is(err, vaultlink.ErrOtherServer) {
		return nil
	}
	if err != nil {
		return err
	}
	return u.deps.Links.ForgetVault(ctx, id)
}

// ExportAccount reads what the server holds of the account.
type ExportAccount struct{ deps Deps }

// NewExportAccount returns the use case over the dependencies.
func NewExportAccount(deps Deps) *ExportAccount { return &ExportAccount{deps: deps} }

// Execute returns the JSON document of the server. A device with no identity gets session.ErrNoIdentity and the
// server is not asked.
func (u *ExportAccount) Execute(ctx context.Context) ([]byte, error) {
	if _, err := u.deps.Identity.GetPublicIdentity(ctx); err != nil {
		return nil, err
	}
	return u.deps.Account.ExportAccount(ctx)
}
