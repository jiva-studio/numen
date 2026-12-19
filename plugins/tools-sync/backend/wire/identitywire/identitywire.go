// Package identitywire answers the method of the views of Numen Sync about the identity of this device, which the window
// reads before Sync syncs a vault.
package identitywire

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/identitysetup"
)

// Identity answers the method about the identity of this device.
type Identity struct {
	setup *identitysetup.GetOrCreate
}

// New returns the method over the creation of the identity of setup.
func New(setup *identitysetup.GetOrCreate) *Identity { return &Identity{setup: setup} }

// GetOrCreateIdentity has the host create the identity of this device where there is none, unless the request is read
// only, and reports whether its backup is made.
func (i *Identity) GetOrCreateIdentity(ctx context.Context, req api.GetOrCreateIdentityRequest) (api.GetOrCreateIdentityResponse, error) {
	read := i.setup.Execute
	if req.IsReadOnly {
		read = i.setup.IsBackedUp
	}
	isBackedUp, err := read(ctx)
	return api.GetOrCreateIdentityResponse{IsBackedUp: isBackedUp}, err
}
