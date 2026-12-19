// Package identitysetup gives Numen Sync the identity of this device before the person turns it on, buys a plan or links
// a license key: the host creates one where there is none, and the window asks for its backup before it goes on.
package identitysetup

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

// Creator has the host create the identity of this device where there is none.
type Creator interface {
	GetOrCreateIdentity(ctx context.Context) (session.Identity, error)
}

// GetOrCreate returns whether the backup of the identity of this device is made, creating the identity where there is none.
type GetOrCreate struct{ creator Creator }

// NewGetOrCreate returns the use case over the host.
func NewGetOrCreate(creator Creator) *GetOrCreate {
	return &GetOrCreate{creator: creator}
}

// Execute returns whether the backup is made. A key store that refuses fails with session.ErrKeyStore, and a pending
// restore with the error of the host; nothing is created then.
func (u *GetOrCreate) Execute(ctx context.Context) (bool, error) {
	identity, err := u.creator.GetOrCreateIdentity(ctx)
	if err != nil {
		return false, err
	}
	return identity.IsBackedUp, nil
}
