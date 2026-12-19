package synctest

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/shared/identity"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokeanswer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokebounds"
)

// chosen is a device on which the person chose Numen Sync.
type chosen struct{}

func (chosen) Execute(context.Context) (bool, error) { return true, nil }

// Join completes the pending restore of the computer as Numen Account does: it reads the chain of the account of the recovery
// key from the server and completes the restore with it, or with none for a new account. It returns whether a restore was pending.
func (c *Computer) Join(ctx context.Context) (bool, error) {
	pending, err := c.Account.GetPendingRestore(ctx)
	if err != nil || !pending.IsPending {
		return false, err
	}
	challenge, err := syncclient.NewSignInClient(c.Server.URL, c.Server.NewHTTP(), c.Clock.Now).GetChainReadChallenge(ctx, pending.RootSignKey)
	if err != nil {
		return false, err
	}
	signature, err := c.Account.SignAsRecovery(ctx, challenge.Message)
	if err != nil {
		return false, err
	}
	reader := syncclient.NewAccountClient(c.Server.URL, c.Server.NewHTTP(), func() string { return "" })
	chain, isFound, err := reader.GetAccountChainByRoot(ctx, challenge.ID, pending.RootSignKey, signature)
	if err != nil {
		return false, err
	}
	if !isFound {
		chain = nil
	}
	return true, c.Account.CompleteRestore(ctx, chain)
}

// AnswerRevoke answers the pending revoke of the core with the use case of Numen Sync, as the plugin does while it runs.
func (c *Computer) AnswerRevoke(ctx context.Context) (bool, error) {
	return revokeanswer.NewAnswer(revokeanswer.Deps{
		Core: c.Client, Choice: chosen{}, Endorse: endorse.NewEndorse(c.EndorseDeps()), Boundaries: revokebounds.NewReadBoundaries(c.BoundaryDeps()),
	}).Execute(ctx)
}

// PublishChain publishes the pending chain of the core as Numen Account does, a revoke once Sync answered it, and reports the answer
// of the server to the core. It returns whether a chain was published.
func (c *Computer) PublishChain(ctx context.Context) (bool, error) {
	if _, err := c.AnswerRevoke(ctx); err != nil {
		return false, err
	}
	pending, err := c.Client.GetChainPublish(ctx)
	if err != nil || !pending.IsPending || !pending.IsReady {
		return false, err
	}
	_, err = c.Cloud.AppendChain(ctx, pending.Chain)
	if stale, isStale := errors.AsType[session.ChainStaleError](err); isStale {
		return true, c.Client.PutChainPublished(ctx, false, stale.Head)
	}
	if err != nil {
		return false, err
	}
	return true, c.Client.PutChainPublished(ctx, true, nil)
}

// AdoptChain gives the core the chain the server holds, as Numen Account does, when it is longer than the chain of the core or
// outranks it at a fork. It returns whether the core took it.
func (c *Computer) AdoptChain(ctx context.Context) (bool, error) {
	public, err := c.Account.GetPublicIdentity(ctx)
	if err != nil {
		return false, err
	}
	stored, err := c.Cloud.GetAccountChain(ctx)
	if err != nil {
		return false, err
	}
	server, err := identity.ParseChain(stored)
	if err != nil {
		return false, err
	}
	own, err := identity.ParseChain(public.Chain)
	if err != nil {
		return false, err
	}
	if server.Len() <= own.Len() && !server.IsPreferredOver(own) {
		return false, nil
	}
	return true, c.Client.AdoptChain(ctx, stored)
}

// DeleteAccount deletes the account of the computer on the server as Numen Account does: the computer signs the delete
// challenge with its device key, and the server ends every session of the account.
func (c *Computer) DeleteAccount(ctx context.Context) error {
	if err := c.SignIn(ctx); err != nil {
		return err
	}
	public, err := c.Account.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	challenge, err := syncclient.NewSignInClient(c.Server.URL, c.Server.NewHTTP(), c.Clock.Now).GetAccountDeleteChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return err
	}
	signature, err := c.Account.SignAsDevice(ctx, challenge.Message)
	if err != nil {
		return err
	}
	return syncclient.NewAccountClient(c.Server.URL, c.Server.NewHTTP(), c.getToken).DeleteAccount(ctx, challenge.ID, signature)
}
