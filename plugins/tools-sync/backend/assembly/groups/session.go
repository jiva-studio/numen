package groups

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/failure"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signin"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncchoice"
)

// Session is what the sign-in of this device works with. Chains and Choices are optional; Report writes a failed sign-in to
// the log. Choices keeps whether the person chose Numen Sync on this device, and a vault of Host that Links links to the
// server counts as that choice. Keeper, optional, receives the request to keep the backend running while the choice
// holds, and Warn logs a failed request.
type Session struct {
	Identity signin.Identity
	Server   signin.Server
	Health   ports.Health
	Clock    ports.Clock
	Chains   signin.Chains
	Jitter   ports.Jitter
	Report   func(ctx context.Context, err error)
	Choices  ports.SyncChoice
	Host     ports.Host
	Links    ports.Links
	Keeper   ports.ProcessKeeper
	Warn     func(message string, err error)
}

// NewKeep returns the use case that keeps this device signed in and reports the sign-ins that fail, and the sign-in it
// keeps, which holds the token of the session. Without Choices the sign-in does not wait for the choice of Numen Sync.
func (g Session) NewKeep() (*session.Keep, *signin.SignIn) {
	var choice signin.Choice
	if g.Choices != nil {
		choice = syncchoice.NewGetChoice(syncchoice.GetDeps{Identity: g.Identity, Choice: g.Choices, Host: g.Host, Links: g.Links, Keeper: g.Keeper, Warn: g.Warn})
	}
	signIn := signin.NewSignIn(signin.Deps{Identity: g.Identity, Server: g.Server, Clock: g.Clock, Chains: g.Chains, Choice: choice})
	return session.NewKeep(session.Deps{
		SignIn: signIn, Failures: failure.NewFailures(failure.Deps{Health: g.Health, Jitter: g.Jitter, Report: g.Report}), Clock: g.Clock, Chains: g.Chains,
	}), signIn
}

// NewChoosingKeep returns what NewKeep returns, and the use case that records the choice of Numen Sync and starts the
// sign-in that waits for it.
func (g Session) NewChoosingKeep() (*session.Keep, *signin.SignIn, *syncchoice.Choose) {
	keep, signIn := g.NewKeep()
	return keep, signIn, syncchoice.NewChoose(syncchoice.Deps{Identity: g.Identity, Choice: g.Choices, Wake: keep.Wake})
}
