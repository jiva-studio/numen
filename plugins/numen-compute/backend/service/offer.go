package service

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/agentoffer"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/signin"
)

// recordedSessions are the sessions of this device, whose every sign-in the offer of the tools of Compute to the agent
// takes. With isForPerson they serve requests the person made just now, which open a deleted account again; without it, work the
// plugin or the application started on its own, which does not.
type recordedSessions struct {
	sessions    *signin.SignIn
	offer       *agentoffer.Offer
	isForPerson bool
}

// GetAccess returns the access of a live session, signing in where needed, and records the outcome.
func (r recordedSessions) GetAccess(ctx context.Context) (session.Access, error) {
	getAccess := r.sessions.GetAccess
	if r.isForPerson {
		getAccess = r.sessions.GetAccessForPerson
	}
	access, err := getAccess(ctx)
	r.offer.Record(ctx, err)
	return access, err
}

// Refresh signs in again after the server refused the failed token, and records the outcome.
func (r recordedSessions) Refresh(ctx context.Context, failed string) error {
	err := r.sessions.Refresh(ctx, failed)
	r.offer.Record(ctx, err)
	return err
}

// GetLiveAccess returns the access of a live session without signing in.
func (r recordedSessions) GetLiveAccess(ctx context.Context) (session.Access, error) {
	return r.sessions.GetLiveAccess(ctx)
}
