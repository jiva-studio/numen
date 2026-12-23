// Package usage reads how much of the monthly allowance of the account is used.
package usage

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/usage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

// Deps are what the read needs.
type Deps struct {
	Sessions ports.ExistingIdentitySessions
	Server   ports.UsageServer
}

// Reader reads the usage of the account of this device. It creates no identity: without one no server is asked.
type Reader struct {
	deps Deps
}

// New returns the reader over the dependencies.
func New(deps Deps) *Reader {
	return &Reader{deps: deps}
}

// GetUsage returns the usage the Compute server counts now. A read whose token the server refused is sent once more
// after a new sign-in. A device without an identity gets session.ErrNoIdentity.
func (r *Reader) GetUsage(ctx context.Context) (usage.Usage, error) {
	access, err := r.deps.Sessions.GetExistingAccess(ctx)
	if err != nil {
		return usage.Usage{}, err
	}
	read, err := r.deps.Server.GetUsage(ctx, access.Addresses.Server, access.Token)
	if !errors.Is(err, session.ErrUnauthenticated) {
		return read, err
	}
	if err := r.deps.Sessions.Refresh(ctx, access.Token); err != nil {
		return usage.Usage{}, err
	}
	if access, err = r.deps.Sessions.GetExistingAccess(ctx); err != nil {
		return usage.Usage{}, err
	}
	return r.deps.Server.GetUsage(ctx, access.Addresses.Server, access.Token)
}
