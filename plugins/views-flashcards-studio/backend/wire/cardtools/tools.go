// Package cardtools provides the MCP tools that read and edit card models, decks and cards.
package cardtools

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

var errNoVault = errors.New("the call names no vault")

// The keys of the context the host passes to a tool about the window the agent
// was started from. The review writes them, under this plugin's id, as the
// context of the request.
const (
	requestedDeck     = "md.numen.views.flashcards.studio/deck"
	requestedCard     = "md.numen.views.flashcards.studio/card"
	requestedTemplate = "md.numen.views.flashcards.studio/template"
)

// vaultSource finds the selector of a vault by its id.
type vaultSource func(domain.VaultID) host.VaultSelector

// getVault returns the vault the agent's call runs in.
func (s vaultSource) getVault(ctx context.Context) (domain.Vault, error) {
	id := tools.GetVault(ctx)
	if id == "" {
		return domain.Vault{}, errNoVault
	}
	v, err := s(domain.VaultID(id)).GetVault(ctx)
	if errors.Is(err, host.ErrUnknownVault) {
		return domain.Vault{}, errors.New("the agent vault is not registered in this installation")
	}
	return v, err
}

// BuildRegistry registers the tools that read cards and card models, the tools that edit decks, and
// the tools that make and change card models.
func BuildRegistry(read *ReadTools, decks *DeckTools, cardModels *CardModelTools) (*tools.Registry, error) {
	registry := tools.New()
	// gomutants:disable-next-line BRANCH_IF reason="Static tool specifications with distinct names always register on a new registry."
	if err := addEach(registry, read.addTools, decks.addTools, cardModels.addTools); err != nil {
		return nil, err
	}
	return registry, nil
}

func addEach(registry *tools.Registry, adds ...func(*tools.Registry) error) error {
	for _, add := range adds {
		// gomutants:disable-next-line BRANCH_IF reason="Static tool specifications with distinct names always register on a new registry."
		if err := add(registry); err != nil {
			return err
		}
	}
	return nil
}
