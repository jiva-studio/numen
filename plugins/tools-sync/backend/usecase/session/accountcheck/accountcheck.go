// Package accountcheck drops what the sync holds for an account once the identity of this device is gone or belongs to
// another account.
package accountcheck

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Holder keeps something of the account the session signed in to.
type Holder interface {
	DropAccount()
}

// Identity is the identity of this device.
type Identity struct {
	identity ports.Identity
	holders  []Holder
}

// NewIdentity returns the identity read through identity.
func NewIdentity(identity ports.Identity, holders ...Holder) *Identity {
	return &Identity{identity: identity, holders: holders}
}

// GetPublicIdentity returns what is public of the identity.
func (i *Identity) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	return i.identity.GetPublicIdentity(ctx)
}

// SignAsDevice signs the message with the key of the device.
func (i *Identity) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	return i.identity.SignAsDevice(ctx, message)
}
