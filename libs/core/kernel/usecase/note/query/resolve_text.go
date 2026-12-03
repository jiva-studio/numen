package query

import (
	"context"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"
)

// TextLink is a wikilink as written in a text, once for each distinct way of writing it.
type TextLink struct {
	// Raw is the link with its brackets, Address what it points at and Text the words shown for it.
	Raw     string
	Address string
	Text    string
}

// ResolvedText is the wikilinks of a text and where the requested addresses and those links land.
type ResolvedText struct {
	Links     []TextLink
	Addresses []domain.ResolvedAddress
}

// ResolveText resolves the addresses asked and the wikilinks of the text, as written in note `from`. An
// address that resolves to nothing is omitted, and each is listed once, the addresses asked first.
func (u *ResolveLinks) ResolveText(
	ctx context.Context, vaultID domain.VaultID, from string, addresses []string, text string,
) (ResolvedText, error) {
	return resolveText(ctx, u.ListResolved, vaultID, from, addresses, text)
}

// ResolveText resolves the addresses asked and the wikilinks of the text like ResolveLinks.ResolveText, in a
// registered vault.
func (u *ResolveVaultLinks) ResolveText(
	ctx context.Context, vaultID domain.VaultID, from string, addresses []string, text string,
) (ResolvedText, error) {
	return resolveText(ctx, u.ListResolved, vaultID, from, addresses, text)
}

type listResolved func(ctx context.Context, vaultID domain.VaultID, from string, targets []string) ([]domain.ResolvedAddress, error)

func resolveText(
	ctx context.Context, list listResolved, vaultID domain.VaultID, from string, addresses []string, text string,
) (ResolvedText, error) {
	links := listTextLinks(text)
	requested := slices.Clone(addresses)
	for _, link := range links {
		requested = append(requested, link.Address)
	}
	found, err := list(ctx, vaultID, from, requested)
	if err != nil {
		return ResolvedText{}, err
	}
	return ResolvedText{Links: links, Addresses: found}, nil
}

func listTextLinks(text string) []TextLink {
	var links []TextLink
	isListed := map[string]bool{}
	for _, link := range markdown.FindTextWikilinks(text) {
		raw := text[link.At:link.To]
		if isListed[raw] {
			continue
		}
		isListed[raw] = true
		links = append(links, TextLink{Raw: raw, Address: link.Target.String(), Text: getWikilinkText(link.Inside)})
	}
	return links
}

func getWikilinkText(inside string) string {
	if _, after, ok := strings.Cut(inside, "|"); ok {
		return strings.TrimSpace(after)
	}
	return strings.TrimSpace(inside)
}
