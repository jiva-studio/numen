package groups

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/accountcheck"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/contact"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/deletedaccount"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/failure"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncchoice"
)

// Session is what the sign-in of this device works with. Chains and Choices are optional; Report writes a failed sign-in to
// the log. Choices keeps whether the person chose Numen Sync on this device, and a vault of Host that Links links to the
// server counts as that choice. Keeper, optional, receives the request to keep the backend running while the choice
// holds, and Warn logs a failed request. Forgetter and Errors, optional with Choices and Host, drop the links of the vaults and
// their sync errors once the server refuses the sign-in because the account was deleted.
type Session struct {
	Identity  signin.Identity
	Server    signin.Server
	Health    ports.Health
	Clock     ports.Clock
	Chains    signin.Chains
	Jitter    ports.Jitter
	Report    func(ctx context.Context, err error)
	Choices   ports.SyncChoice
	Host      ports.Host
	Links     ports.Links
	Keeper    ports.ProcessKeeper
	Warn      func(message string, err error)
	Forgetter deletedaccount.Links
	Errors    deletedaccount.VaultErrors
}

// NewKeep returns the use case that keeps this device signed in and reports the sign-ins that fail, and the sign-in it
// keeps, which holds the token of the session. Without Choices the sign-in does not wait for the choice of Numen Sync.
func (g Session) NewKeep() (*session.Keep, *signin.SignIn) {
	if g.Choices == nil {
		return g.newKeep(nil, nil)
	}
	return g.newKeep(nil, g.NewGetChoice())
}

// NewChoosingKeep returns what NewKeep returns, and the use case that records the choice of Numen Sync and starts the
// sign-in that waits for it. The sign-ins read the choice from choice and record in met how they ended.
func (g Session) NewChoosingKeep(met *contact.Contact, choice signin.Choice) (*session.Keep, *signin.SignIn, *syncchoice.Choose) {
	keep, signIn := g.newKeep(met, choice)
	return keep, signIn, syncchoice.NewChoose(syncchoice.Deps{Identity: g.Identity, Choice: g.Choices, Wake: keep.Wake})
}

// NewIdentityCheck returns the identity of this device that drops what the holders keep once the device holds no identity
// or an identity of another account.
func (g Session) NewIdentityCheck(holders ...accountcheck.Holder) *accountcheck.Identity {
	return accountcheck.NewIdentity(g.Identity, holders...)
}

func (g Session) newKeep(met *contact.Contact, choice signin.Choice) (*session.Keep, *signin.SignIn) {
	var recorder session.Contact
	if met != nil {
		recorder = met
	}
	signIn := signin.NewSignIn(signin.Deps{Identity: g.Identity, Server: g.Server, Clock: g.Clock, Chains: g.Chains, Choice: choice})
	return session.NewKeep(session.Deps{
		SignIn: signIn, Failures: failure.NewFailures(failure.Deps{Health: g.Health, Jitter: g.Jitter, Report: g.Report}), Clock: g.Clock, Chains: g.Chains, Contact: recorder,
		Deleted: g.newDeletedAccount(),
	}), signIn
}

func (g Session) newDeletedAccount() session.DeletedAccount {
	if g.Choices == nil || g.Host == nil || g.Forgetter == nil || g.Errors == nil {
		return nil
	}
	return deletedaccount.NewForget(deletedaccount.Deps{Identity: g.Identity, Vaults: g.Host, Links: g.Forgetter, Choice: g.Choices, Health: g.Health, Errors: g.Errors})
}

// NewGetChoice returns the use case that reads, on this device, whether the person chose Numen Sync on it. Choices must
// be set. The readers of one runtime share one, which keeps the last answer the Keeper confirmed.
func (g Session) NewGetChoice() *syncchoice.GetChoice {
	return syncchoice.NewGetChoice(syncchoice.GetDeps{Identity: g.Identity, Choice: g.Choices, Host: g.Host, Links: g.Links, Keeper: g.Keeper, Warn: g.Warn})
}
