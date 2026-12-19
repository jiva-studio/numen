// Package restoretest completes the pending restore of a test computer as Numen Account does, so the tests of Sync
// make a second device of an account without the Account plugin.
package restoretest

import (
	"context"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
)

// Complete reads the chain of the account of the recovery key from the server at address and completes the pending
// restore of the core with it, or with none for a new account. It returns whether a restore was pending.
func Complete(ctx context.Context, core *account.Client, address string, client *http.Client, now func() time.Time) (bool, error) {
	pending, err := core.GetPendingRestore(ctx)
	if err != nil || !pending.IsPending {
		return false, err
	}
	challenge, err := syncclient.NewSignInClient(address, client, now).GetChainReadChallenge(ctx, pending.RootSignKey)
	if err != nil {
		return false, err
	}
	signature, err := core.SignAsRecovery(ctx, challenge.Message)
	if err != nil {
		return false, err
	}
	reader := syncclient.NewAccountClient(address, client, func() string { return "" })
	chain, isFound, err := reader.GetAccountChainByRoot(ctx, challenge.ID, pending.RootSignKey, signature)
	if err != nil {
		return false, err
	}
	if !isFound {
		chain = nil
	}
	return true, core.CompleteRestore(ctx, chain)
}
