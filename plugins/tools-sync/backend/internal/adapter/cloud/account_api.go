package cloud

import (
	"context"

	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
)

// AccountAPI is the chain of the account on the sign-in server.
type AccountAPI struct {
	session  credentials
	account  *accountclient.AccountClient
	snapshot chainReads
}

// NewAccountAPI returns the account at the sign-in address of the config.
func NewAccountAPI(cfg Config) *AccountAPI {
	return &AccountAPI{
		session: newCredentials(cfg), account: accountclient.NewAccountClient(cfg.SignInAddress, cfg.getRPC(), cfg.Token), snapshot: nil,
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
