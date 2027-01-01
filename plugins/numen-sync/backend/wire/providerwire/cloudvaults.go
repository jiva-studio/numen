package providerwire

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/vaultprovider"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/errorwire"
)

// CloudVaults holds the last complete catalog of one account on one server.
type CloudVaults struct {
	isClosed   func() bool
	mu         sync.Mutex
	generation uint64
	listed     []api.RemoteVault
}

// NewCloudVaults returns an empty listing for the lifetime of the server session.
func NewCloudVaults(isClosed func() bool) *CloudVaults {
	return &CloudVaults{isClosed: isClosed, mu: sync.Mutex{}, generation: 0, listed: nil}
}

// DropAccount invalidates the catalog and all reads that started with it.
func (c *CloudVaults) DropAccount() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	c.listed = nil
}

func (c *CloudVaults) begin() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	return c.generation
}

func (c *CloudVaults) isCurrent(generation uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return generation == c.generation && !c.isClosed()
}

func (c *CloudVaults) finish(generation uint64, listed []api.RemoteVault, err error) ([]api.RemoteVault, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation || c.isClosed() {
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

// CatalogSources are the dependencies for the cloud vaults of the active session.
type CatalogSources struct {
	Identity ports.Identity
	Status   listvaults.Status
	Vaults   interface {
		ReadRemoteVaults(context.Context, api.ListRemoteVaultsRequest) (api.ListRemoteVaultsResponse, error)
		ListVaults(context.Context, api.ListVaultsRequest) (api.ListVaultsResponse, error)
	}
	Failures *errorwire.Failures
}

func (b CatalogSources) checkCloudAccess(ctx context.Context) error {
	public, err := b.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	if public.IsRevoked {
		return sessiondomain.DeviceRevokedError{Chain: public.Chain, Cause: nil}
	}
	status, err := b.Status.Execute(ctx)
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

// List returns the catalog joined to the current local links, with the account and choice checked on both sides
// of the read.
func (c *CloudVaults) List(ctx context.Context, b CatalogSources) ([]vaultprovider.RemoteVault, error) {
	if err := b.checkCloudAccess(ctx); err != nil {
		c.DropAccount()
		if IgnoreNotSetUp(err) == nil {
			return []vaultprovider.RemoteVault{}, nil
		}
		return nil, NewActionError(b.Failures.Describe(ctx, api.MethodListRemoteVaults, err))
	}
	generation := c.begin()
	listed, err := b.Vaults.ReadRemoteVaults(ctx, api.ListRemoteVaultsRequest{})
	if err = IgnoreNotSetUp(err); err != nil {
		err = b.Failures.Describe(ctx, api.MethodListRemoteVaults, err)
	}
	remote, err := c.finish(generation, listed.Vaults, err)
	if err != nil {
		return nil, NewActionError(err)
	}
	if len(remote) == 0 {
		return []vaultprovider.RemoteVault{}, nil
	}
	local, err := b.Vaults.ListVaults(ctx, api.ListVaultsRequest{})
	if err != nil {
		return nil, NewActionError(b.Failures.Describe(ctx, api.MethodListVaults, err))
	}
	if err := b.checkCloudAccess(ctx); err != nil {
		c.DropAccount()
		return nil, NewActionError(b.Failures.Describe(ctx, api.MethodListRemoteVaults, err))
	}
	if !c.isCurrent(generation) {
		return nil, context.Canceled
	}
	return JoinRemoteVaults(remote, local.Vaults), nil
}
