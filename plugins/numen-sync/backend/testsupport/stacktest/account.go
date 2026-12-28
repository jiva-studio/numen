package stacktest

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/accountsession"
)

// AppendChain presents the chain at the account server under a session of Numen Account, as Numen Account publishes a chain, and
// returns the chain the server stores after the call.
func (s *Session) AppendChain(ctx context.Context, chain []byte) ([]byte, error) {
	client, err := s.openAccount(ctx)
	if err != nil {
		return nil, err
	}
	return client.AppendChain(ctx, chain)
}

// DeleteAccount deletes the account of this device on the account server: the device signs the delete challenge with its key as
// Numen Account, and the server ends every session of the account.
func (s *Session) DeleteAccount(ctx context.Context) error {
	client, err := s.openAccount(ctx)
	if err != nil {
		return err
	}
	public, err := s.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	challenge, err := accountclient.NewSignInClient(s.Server.AccountURL, s.NewHTTP(), s.Clock.Now).GetAccountDeleteChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return err
	}
	signature, err := s.Identity.SignForPlugin(accountprotocol.AccountPluginID, challenge.Message)
	if err != nil {
		return err
	}
	return client.DeleteAccount(ctx, challenge.ID, signature)
}

func (s *Session) openAccount(ctx context.Context) (*accountclient.AccountClient, error) {
	token, err := accountsession.SignIn(ctx, s.Identity, s.Identity, s.Server.AccountURL, s.NewHTTP(), s.Clock.Now)
	if err != nil {
		return nil, err
	}
	return accountclient.NewAccountClient(s.Server.AccountURL, s.NewHTTP(), func() string { return token }), nil
}
