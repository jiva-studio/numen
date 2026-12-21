package service

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/agentoffer"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/signin"
)

// recordedSessions are the sessions of this device, whose every sign-in the offer of transcription to the agent takes.
type recordedSessions struct {
	sessions *signin.SignIn
	offer    *agentoffer.Offer
}

// GetAccess returns the access of a live session, signing in where needed, and records the outcome.
func (r recordedSessions) GetAccess(ctx context.Context) (session.Access, error) {
	access, err := r.sessions.GetAccess(ctx)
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

// watchOffer checks the offer of transcription to the agent at once, then each time the identity of this device
// changes, until ctx ends.
func watchOffer(ctx context.Context, offer *agentoffer.Offer) {
	offer.Check(ctx)
	ticker := time.NewTicker(identityReadInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			offer.CheckIdentity(ctx)
		}
	}
}
