package groups

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/failure"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signin"
)

// Session is what the sign-in of this device works with. Chains is optional; Report writes a failed sign-in to the log.
type Session struct {
	Identity signin.Identity
	Server   signin.Server
	Health   ports.Health
	Clock    ports.Clock
	Chains   signin.Chains
	Jitter   ports.Jitter
	Report   func(ctx context.Context, err error)
}

// NewKeep returns the use case that keeps this device signed in and reports the sign-ins that fail, and the sign-in it
// keeps, which holds the token of the session.
func (g Session) NewKeep() (*session.Keep, *signin.SignIn) {
	signIn := signin.NewSignIn(signin.Deps{Identity: g.Identity, Server: g.Server, Clock: g.Clock, Chains: g.Chains})
	return session.NewKeep(session.Deps{
		SignIn: signIn, Failures: failure.NewFailures(failure.Deps{Health: g.Health, Jitter: g.Jitter, Report: g.Report}), Clock: g.Clock, Chains: g.Chains,
	}), signIn
}
