package wire

import (
	"context"
	"slices"
	"strings"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
)

// ResolveAddresses resolves the addresses of a request and the wikilinks of its
// text within one vault. An address that resolves to nothing is omitted from the
// result. Every window that resolves links uses it.
func ResolveAddresses(
	ctx context.Context, resolve LinkResolver, vault domain.VaultID, r *v1.ResolveAddressesRequest,
) (*v1.ResolveAddressesResponse, error) {
	inText, addresses := getTextLinks(r.GetText())
	requested := append(slices.Clone(r.GetAddresses()), addresses...)
	found, err := resolve.ListResolved(ctx, vault, r.GetFrom(), requested)
	if err != nil {
		return nil, err
	}

	out := &v1.ResolveAddressesResponse{Links: inText}
	for _, one := range found {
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

func getTextLinks(text string) ([]*v1.TextLink, []string) {
	var links []*v1.TextLink
	var addresses []string
	isListed := map[string]bool{}
	isAddressed := map[string]bool{}
	for _, link := range markdown.FindTextWikilinks(text) {
		raw := text[link.At:link.To]
		if isListed[raw] {
			continue
		}
		isListed[raw] = true
		address := link.Target.String()
		links = append(links, &v1.TextLink{
			Raw:     raw,
			Address: address,
			Text:    getWikilinkText(link.Inside),
		})
		if !isAddressed[address] {
			isAddressed[address] = true
			addresses = append(addresses, address)
		}
	}
	return links, addresses
}

func getWikilinkText(inside string) string {
	if _, after, ok := strings.Cut(inside, "|"); ok {
		return strings.TrimSpace(after)
	}
	return strings.TrimSpace(inside)
}

// LinkResolver finds where addresses written in one note of a vault land.
type LinkResolver interface {
	ListResolved(ctx context.Context, vaultID domain.VaultID, from string, targets []string) ([]query.ResolvedAddress, error)
}
