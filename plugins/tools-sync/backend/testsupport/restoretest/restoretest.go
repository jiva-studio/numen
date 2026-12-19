// Package restoretest completes the pending restore of a test computer as Numen Account does, so the tests of Sync
// make a second device of an account without the Account plugin.
package restoretest

import (
	"context"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
)

// Complete reads the chain of the account of the recovery key from the account server at address, signed as Numen Account signs it
// with the recovery key the fake holds, and completes the pending restore of the core with it, or with none for a new account. It returns
// whether a restore was pending.
func Complete(ctx context.Context, core *account.Client, fake *accounttest.Fake, address string, client *http.Client, now func() time.Time) (bool, error) {
	pending, err := core.GetPendingRestore(ctx)
	if err != nil || !pending.IsPending {
		return false, err
	}
	challenge, err := accountclient.NewSignInClient(address, client, now).GetChainReadChallenge(ctx, pending.RootSignKey)
	if err != nil {
		return false, err
	}
	signature, err := fake.SignRecoveryForPlugin(accountprotocol.AccountPluginID, challenge.Message)
	if err != nil {
		return false, err
	}
	reader := accountclient.NewAccountClient(address, client, func() string { return "" })
	chain, isFound, err := reader.GetAccountChainByRoot(ctx, challenge.ID, pending.RootSignKey, signature)
	if err != nil {
		return false, err
	}
	if !isFound {
		chain = nil
	}
	return true, core.CompleteRestore(ctx, chain)
}
