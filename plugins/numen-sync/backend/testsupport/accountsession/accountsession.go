// Package accountsession signs a test device in at the account server as Numen Account signs it in. A session of Numen
// Account may buy a plan, write the chain and delete the account, where a session of Sync may only read.
package accountsession

import (
	"context"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
)

// Identity reads the public identity of the device that signs in.
type Identity interface {
	GetPublicIdentity(ctx context.Context) (session.Identity, error)
}

// Signer signs a message as the core signs it for the plugin of the id.
type Signer interface {
	SignForPlugin(pluginID string, message []byte) ([]byte, error)
}

// SignIn signs the device in at the account server at address, with the key signer holds for Numen Account, and returns
// the token of the session.
func SignIn(ctx context.Context, identity Identity, signer Signer, address string, client *http.Client, now func() time.Time) (string, error) {
	public, err := identity.GetPublicIdentity(ctx)
	if err != nil {
		return "", err
	}
	signIn := accountclient.NewSignInClient(address, client, now)
	challenge, err := signIn.GetChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return "", err
	}
	signature, err := signer.SignForPlugin(accountprotocol.AccountPluginID, challenge.Message)
	if err != nil {
		return "", err
	}
	opened, err := signIn.SignIn(ctx, accountclient.Proof{ChallengeID: challenge.ID, DeviceSignKey: public.DeviceSignKey, Signature: signature, Chain: public.Chain})
	if err != nil {
		return "", err
	}
	return opened.Token, nil
}
