package service

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

// backgroundSessions are the sessions of this device for work that serves no person's action, such as indexing: they
// use a live session only and never sign in or create an identity.
type backgroundSessions struct {
	live ports.LiveSession
}

func (b backgroundSessions) GetAccess(ctx context.Context) (session.Access, error) {
	access, err := b.live.GetLiveAccess(ctx)
	if err != nil {
		return session.Access{}, err
	}
	if access.Token == "" {
		return session.Access{}, session.ErrNotSignedIn
	}
	return access, nil
}

func (backgroundSessions) Refresh(context.Context, string) error {
	return session.ErrNotSignedIn
}
