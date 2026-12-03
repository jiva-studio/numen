package wire

import (
	"context"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ResolveAddresses answers where the addresses of a request and the wikilinks of its text land within
// one vault. Every window that resolves links uses it.
func ResolveAddresses(
	ctx context.Context, resolve LinkResolver, vault domain.VaultID, r *v1.ResolveAddressesRequest,
) (*v1.ResolveAddressesResponse, error) {
	found, err := resolve.ResolveText(ctx, vault, r.GetFrom(), r.GetAddresses(), r.GetText())
	if err != nil {
		return nil, err
	}

	out := &v1.ResolveAddressesResponse{}
	for _, link := range found.Links {
		out.Links = append(out.Links, &v1.TextLink{Raw: link.Raw, Address: link.Address, Text: link.Text})
	}
	for _, one := range found.Addresses {
		resolvedVault, crossed := one.Link.ResolveVault(vault)
		out.ResolvedAddresses = append(out.ResolvedAddresses, &v1.ResolvedAddress{
			Address:     one.Address,
			Path:        one.Link.To,
			VaultId:     string(resolvedVault),
			IsCrossed:   crossed,
			IsAmbiguous: one.Link.IsAmbiguous,
		})
	}
	return out, nil
}

// LinkResolver finds where addresses and the wikilinks of a text written in one note of a vault land.
type LinkResolver interface {
	ResolveText(ctx context.Context, vaultID domain.VaultID, from string, addresses []string, text string) (query.ResolvedText, error)
}
