package host

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// LinkClient calls HostLinkService for the links of a vault.
type LinkClient struct {
	links numenv1connect.HostLinkServiceClient
	vault string
}

var _ LinkLookup = (*LinkClient)(nil)

// With returns the client for the vault with the given identity.
func (c *LinkClient) With(id domain.VaultID) *LinkClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

func (c *LinkClient) ListLinks(ctx context.Context, from string) ([]domain.ResolvedLink, error) {
	res, err := c.links.ListLinks(ctx, request(c.vault, &v1.ListLinksRequest{Path: from}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	return readLinks(res.Msg.GetLinks()), nil
}

func (c *LinkClient) ListBacklinks(ctx context.Context, to string) ([]domain.ResolvedLink, error) {
	res, err := c.links.ListBacklinks(ctx, request(c.vault, &v1.HostLinkServiceListBacklinksRequest{Path: to}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	return readLinks(res.Msg.GetLinks()), nil
}

func (c *LinkClient) ResolveLinks(ctx context.Context, from string, targets []string) (map[string]domain.ResolvedLink, error) {
	res, err := c.links.ResolveLinks(ctx, request(c.vault, &v1.ResolveLinksRequest{Path: from, Addresses: targets}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	out := make(map[string]domain.ResolvedLink, len(res.Msg.GetLinks()))
	for key, one := range res.Msg.GetLinks() {
		out[key] = readLink(one)
	}
	return out, nil
}
