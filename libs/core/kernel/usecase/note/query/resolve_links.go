package query

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
)

// ResolveLinks finds where addresses written in one note land.
type ResolveLinks struct {
	links noteport.LinkQueries
}

func NewResolveLinks(links noteport.LinkQueries) *ResolveLinks {
	return &ResolveLinks{links: links}
}

// Execute resolves each address as written, and omits an address that resolves to nothing.
func (u *ResolveLinks) Execute(
	ctx context.Context, vaultID domain.VaultID, from string, targets []string,
) (map[string]domain.ResolvedLink, error) {
	return u.links.ResolveLinks(ctx, vaultID, from, targets)
}

// ListResolved resolves the addresses like Execute and lists them in the order asked, once each: an address
// asked twice is listed once, and one that resolves to nothing is not listed.
func (u *ResolveLinks) ListResolved(
	ctx context.Context, vaultID domain.VaultID, from string, targets []string,
) ([]domain.ResolvedAddress, error) {
	found, err := u.Execute(ctx, vaultID, from, targets)
	if err != nil {
		return nil, err
	}
	return listResolvedInOrder(targets, found), nil
}

func listResolvedInOrder(targets []string, found map[string]domain.ResolvedLink) []domain.ResolvedAddress {
	listed := make([]domain.ResolvedAddress, 0, len(found))
	seen := make(map[string]bool, len(found))
	for _, address := range targets {
		link, isFound := found[address]
		if !isFound || seen[address] {
			continue
		}
		seen[address] = true
		listed = append(listed, domain.ResolvedAddress{Address: address, Link: link})
	}
	return listed
}
