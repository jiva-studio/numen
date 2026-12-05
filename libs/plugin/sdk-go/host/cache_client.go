package host

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// CacheClient calls HostCacheService for the plugin's cache of a vault.
type CacheClient struct {
	cache numenv1connect.HostCacheServiceClient
	vault string
}

var _ CacheStore = (*CacheClient)(nil)

// With returns the client for the vault with the given identity.
func (c *CacheClient) With(id domain.VaultID) *CacheClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

func (c *CacheClient) ReadCache(ctx context.Context, name string) ([]byte, bool, error) {
	res, err := c.cache.ReadCache(ctx, request(c.vault, &v1.ReadCacheRequest{Name: name}))
	if err != nil {
		return nil, false, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, false, err
	}
	return res.Msg.GetContent(), res.Msg.GetIsFound(), nil
}

func (c *CacheClient) WriteCache(ctx context.Context, name string, content []byte) error {
	res, err := c.cache.WriteCache(ctx, request(c.vault, &v1.WriteCacheRequest{Name: name, Content: content}))
	if err != nil {
		return readError(err)
	}
	return fail(res.Msg.GetError())
}
