package cloud

import (
	"context"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
)

// AccountAPI is the chain and the data of the account on the sync server. The export is a stream, read over the client of
// long responses.
type AccountAPI struct {
	session  credentials
	account  *syncclient.AccountClient
	export   *syncclient.AccountClient
	snapshot chainReads
}

// NewAccountAPI returns the account of the server of the config.
func NewAccountAPI(cfg Config) *AccountAPI {
	return &AccountAPI{
		session: newCredentials(cfg), account: syncclient.NewAccountClient(cfg.Address, cfg.getRPC(), cfg.Token),
		export: syncclient.NewAccountClient(cfg.Address, cfg.Stream, cfg.Token), snapshot: nil,
	}
}

// UseSnapshot keeps the chain in the snapshot between its reads.
func (c *AccountAPI) UseSnapshot(snapshot *Snapshot) { c.snapshot = snapshot }

// GetAccountChain returns the chain of the account the server stores.
func (c *AccountAPI) GetAccountChain(ctx context.Context) ([]byte, error) {
	fetch := func() ([]byte, error) {
		return call(ctx, c.session, func() ([]byte, error) { return c.account.GetAccountChain(ctx) })
	}
	if c.snapshot == nil {
		return fetch()
	}
	return c.snapshot.readChain(ctx, fetch)
}

// SendAccountChain signs in again, which sends the chain of this device, so a server that lost devices of the chain
// takes the longer one.
func (c *AccountAPI) SendAccountChain(ctx context.Context) error {
	return c.session.refresh(ctx, c.session.token())
}

// AppendChain presents a longer chain of the account and returns the chain the server stores after the call.
func (c *AccountAPI) AppendChain(ctx context.Context, chain []byte) ([]byte, error) {
	if c.snapshot != nil {
		defer c.snapshot.dropChain()
	}
	return call(ctx, c.session, func() ([]byte, error) { return c.account.AppendChain(ctx, chain) })
}

// DeleteAccount asks the server to delete the account; nothing restores it.
func (c *AccountAPI) DeleteAccount(ctx context.Context, challengeID, signature []byte) error {
	_, err := call(ctx, c.session, func() (struct{}, error) { return struct{}{}, c.account.DeleteAccount(ctx, challengeID, signature) })
	return err
}

// ExportAccount returns the JSON document of what the server holds of the account.
func (c *AccountAPI) ExportAccount(ctx context.Context) ([]byte, error) {
	return call(ctx, c.session, func() ([]byte, error) { return c.export.ExportAccount(ctx) })
}
