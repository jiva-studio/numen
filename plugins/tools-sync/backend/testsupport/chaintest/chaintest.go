// Package chaintest does for a test computer what Numen Account does for the core: it publishes and adopts the
// chain, answers a pending revoke as Sync answers it, and deletes the account, so the tests of Sync run without the
// Account plugin. It writes at the account server under a session of Numen Account, as a session of Sync may only read.
package chaintest

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokeanswer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokebounds"
)

type syncChoice struct{}

func (syncChoice) Execute(context.Context) (bool, error) { return true, nil }

// AnswerRevoke answers the pending revoke of the core with the use case of Numen Sync, on a device where the person
// chose Sync.
func AnswerRevoke(ctx context.Context, c *synctest.Computer) (bool, error) {
	return revokeanswer.NewAnswer(revokeanswer.Deps{
		Core: c.Client, Choice: syncChoice{}, Endorse: endorse.NewEndorse(c.EndorseDeps()), Boundaries: revokebounds.NewReadBoundaries(c.BoundaryDeps()),
	}).Execute(ctx)
}

// PublishChain publishes the pending chain of the core, a revoke once Sync answered it, and reports the answer of the
// server to the core. It returns whether a chain was published.
func PublishChain(ctx context.Context, c *synctest.Computer) (bool, error) {
	if _, err := AnswerRevoke(ctx, c); err != nil {
		return false, err
	}
	pending, err := c.Client.GetChainPublish(ctx)
	if err != nil || !pending.IsPending || !pending.IsReady {
		return false, err
	}
	token, err := signInAsAccount(ctx, c)
	if err != nil {
		return false, err
	}
	_, err = newAccountClient(c, token).AppendChain(ctx, pending.Chain)
	if stale, isStale := errors.AsType[accountprotocol.ChainStaleError](err); isStale {
		return true, c.Client.PutChainPublished(ctx, false, stale.Head)
	}
	if err != nil {
		return false, err
	}
	return true, c.Client.PutChainPublished(ctx, true, nil)
}

// AdoptChain gives the core the chain the server holds when it is longer than the chain of the core or outranks it at
// a fork. It returns whether the core took it.
func AdoptChain(ctx context.Context, c *synctest.Computer) (bool, error) {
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

// DeleteAccount deletes the account of the computer on the account server: the computer signs the delete challenge with
// its device key as Numen Account, and the server ends every session of the account.
func DeleteAccount(ctx context.Context, c *synctest.Computer) error {
	token, err := signInAsAccount(ctx, c)
	if err != nil {
		return err
	}
	public, err := c.Account.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	challenge, err := accountclient.NewSignInClient(c.Server.AccountURL, c.Server.NewHTTP(), c.Clock.Now).GetAccountDeleteChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return err
	}
	signature, err := c.Fake.SignForPlugin(accountprotocol.AccountPluginID, challenge.Message)
	if err != nil {
		return err
	}
	return newAccountClient(c, token).DeleteAccount(ctx, challenge.ID, signature)
}

func newAccountClient(c *synctest.Computer, token string) *accountclient.AccountClient {
	return accountclient.NewAccountClient(c.Server.AccountURL, c.Server.NewHTTP(), func() string { return token })
}

func signInAsAccount(ctx context.Context, c *synctest.Computer) (string, error) {
	public, err := c.Account.GetPublicIdentity(ctx)
	if err != nil {
		return "", err
	}
	signIn := accountclient.NewSignInClient(c.Server.AccountURL, c.Server.NewHTTP(), c.Clock.Now)
	challenge, err := signIn.GetChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return "", err
	}
	signature, err := c.Fake.SignForPlugin(accountprotocol.AccountPluginID, challenge.Message)
	if err != nil {
		return "", err
	}
	opened, err := signIn.SignIn(ctx, accountclient.Proof{ChallengeID: challenge.ID, DeviceSignKey: public.DeviceSignKey, Signature: signature, Chain: public.Chain})
	if err != nil {
		return "", err
	}
	return opened.Token, nil
}
