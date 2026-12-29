package devicelink

import (
	"context"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// PutRevokeProgress takes how a pending revoke goes at the server.
type PutRevokeProgress struct {
	revokes revokeHold
}

// NewPutRevokeProgress returns the use case that takes how a pending revoke goes at the server.
func NewPutRevokeProgress(d Deps) *PutRevokeProgress {
	return &PutRevokeProgress{revokes: d.revokes}
}

// Execute records that the server ended the sessions of the device, that the revoke is held, or that the server found a boundary
// stale, which drops every answer so the plugins answer again. A failure ends the revoke and keeps detail as its reason in the list
// of devices. It returns ErrNoPendingRevoke when no revoke of the device waits for the server.
func (u *PutRevokeProgress) Execute(ctx context.Context, device []byte, progress identitydomain.RevokeProgress, detail string) error {
	store, release := u.revokes.hold(ctx)
	defer release()
	pending := store.removals.find(device)
	if pending == nil {
		return identitydomain.ErrNoPendingRevoke
	}
	switch progress {
	case identitydomain.RevokeSignedOut:
		if !pending.isHeld() {
			pending.progress = progress
		}
	case identitydomain.RevokeHeld:
		pending.progress = progress
	case identitydomain.RevokeBoundaryStale:
		pending.answers = nil
		pending.endHold()
	case identitydomain.RevokeFailed:
		store.failLocked(device, detail)
		return nil
	}
	store.notifyLocked()
	return nil
}
