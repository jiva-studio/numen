package service

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
)

// cloudVaults holds the last complete catalog of one account on one server.
type cloudVaults struct {
	mu         sync.Mutex
	generation uint64
	listed     []api.RemoteVault
}

func newCloudVaults() *cloudVaults {
	return &cloudVaults{mu: sync.Mutex{}, generation: 0, listed: nil}
}

func (c *cloudVaults) DropAccount() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	c.listed = nil
}

func (c *cloudVaults) begin() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	return c.generation
}

func (c *cloudVaults) isCurrent(generation uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return generation == c.generation
}

func (c *cloudVaults) finish(generation uint64, listed []api.RemoteVault, err error) ([]api.RemoteVault, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation {
		return nil, context.Canceled
	}
	if err == nil {
		c.listed = listed
		return listed, nil
	}
	if failure, ok := errors.AsType[*server.APIError](err); ok && failure.Code == server.CodeUnavailable {
		if c.listed != nil {
			return c.listed, nil
		}
	} else {
		c.listed = nil
	}
	return nil, err
}

func (b *Backend) checkCloudAccess(ctx context.Context) error {
	public, err := b.catalogs.Log.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	if public.IsRevoked {
		return sessiondomain.DeviceRevokedError{Chain: public.Chain, Cause: nil}
	}
	status, err := b.listing.Status.Execute(ctx)
	if err != nil {
		return err
	}
	if !status.HasIdentity {
		return sessiondomain.ErrNoIdentity
	}
	if !status.IsChosen {
		return sessiondomain.ErrSyncNotChosen
	}
	return nil
}
