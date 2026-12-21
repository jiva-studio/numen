// Package accountwire answers the methods of the settings view about the account on the server.
package accountwire

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/accountdata"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/identitysetup"
)

type accountUses struct {
	ReadState       *accountdata.ReadState
	DeleteCloudData *accountdata.DeleteCloudData
	ExportAccount   *accountdata.ExportAccount
}

// Account answers the methods of the settings view about the account on the server.
type Account struct {
	uses  *accountUses
	setup *identitysetup.GetOrCreate
}

// New returns the methods with no account data until Use gives them, and the creation of the identity of setup.
func New(setup *identitysetup.GetOrCreate) *Account { return &Account{uses: nil, setup: setup} }

// Use gives the methods the use cases that read the state of the account, delete its cloud data and export it.
func (a *Account) Use(read *accountdata.ReadState, remove *accountdata.DeleteCloudData, export *accountdata.ExportAccount) {
	a.uses = &accountUses{ReadState: read, DeleteCloudData: remove, ExportAccount: export}
}

// GetOrCreateIdentity has the host create the identity of this device where there is none, unless the request is read
// only, and reports whether its backup is made.
func (a *Account) GetOrCreateIdentity(ctx context.Context, req api.GetOrCreateIdentityRequest) (api.GetOrCreateIdentityResponse, error) {
	if a.setup == nil {
		return api.GetOrCreateIdentityResponse{}, errNoAccountData
	}
	read := a.setup.Execute
	if req.IsReadOnly {
		read = a.setup.IsBackedUp
	}
	isBackedUp, err := read(ctx)
	return api.GetOrCreateIdentityResponse{IsBackedUp: isBackedUp}, err
}

func (a *Account) getUses() (accountUses, error) {
	if a.uses == nil {
		return accountUses{}, errNoAccountData
	}
	return *a.uses, nil
}

var errNoAccountData = errors.New("the identity cannot be changed here")

// GetAccountState returns whether this device deleted the cloud data of the account. A device with no identity gets an
// empty answer.
func (a *Account) GetAccountState(ctx context.Context, _ api.GetAccountStateRequest) (api.GetAccountStateResponse, error) {
	uses, err := a.getUses()
	if err != nil {
		return api.GetAccountStateResponse{}, err
	}
	state, err := uses.ReadState.Execute(ctx)
	if errors.Is(err, sessiondomain.ErrNoIdentity) {
		// gomutants:disable-next-line RETURN_ZERO reason="the state of a device with no identity is the zero response"
		return api.GetAccountStateResponse{HasIdentity: false, Account: "", IsDeleted: false}, nil
	}
	if err != nil {
		return api.GetAccountStateResponse{}, err
	}
	return api.GetAccountStateResponse{HasIdentity: true, Account: state.Account, IsDeleted: state.IsDeleted}, nil
}

// DeleteCloudData asks the server to delete the account. A device with no identity gets ErrNoIdentity and the server is
// not asked.
func (a *Account) DeleteCloudData(ctx context.Context, _ api.DeleteCloudDataRequest) (api.DeleteCloudDataResponse, error) {
	uses, err := a.getUses()
	if err != nil {
		return api.DeleteCloudDataResponse{}, err
	}
	return api.DeleteCloudDataResponse{}, uses.DeleteCloudData.Execute(ctx)
}

// ExportAccountData returns what the server holds of the account as a JSON document.
func (a *Account) ExportAccountData(ctx context.Context, _ api.ExportAccountDataRequest) (api.ExportAccountDataResponse, error) {
	uses, err := a.getUses()
	if err != nil {
		return api.ExportAccountDataResponse{}, err
	}
	document, err := uses.ExportAccount.Execute(ctx)
	if err != nil {
		return api.ExportAccountDataResponse{}, err
	}
	return api.ExportAccountDataResponse{Document: string(document)}, nil
}
