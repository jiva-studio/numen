package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/arrange"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/files"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/library"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/links"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/notepath"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/notes"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/query"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/vaults"
)

// call holds the vault one tool call names, the calls on its text versions and search index, and the
// installation's vaults that the vault tools list and open.
type call struct {
	current  domain.VaultID
	texts    Library
	list     ports.VaultList
	getVault func(domain.VaultID) Vault
}

func (t *Tools) open(ctx context.Context) (*call, error) {
	id := tools.GetVault(ctx)
	if id == "" {
		return nil, errNoVault
	}
	current := domain.VaultID(id)
	c := &call{current: current, texts: Library{Versions: nil, Texts: nil, Search: nil, Queries: nil}, list: t.list, getVault: t.getVault}
	if t.getLibrary != nil {
		c.texts = t.getLibrary(current)
	}
	return c, nil
}

func (c *call) createNotes() *notes.UseCase {
	vault := c.getVault(c.current)
	return notes.New(vault.Files, vault.Writer, vault.Index, notepath.NewResolver(vault.Notes, vault.Files))
}

func (c *call) getRelatedNotes() ports.RelatedNoteCreator {
	return c.getVault(c.current).RelatedNotes
}

func (c *call) createFinder() *notes.Finder {
	vault := c.getVault(c.current)
	return notes.NewFinder(vault.Files, vault.Notes)
}

func (c *call) createFiles() *files.UseCase {
	vault := c.getVault(c.current)
	return files.New(vault.Files, vault.Writer, vault.Index)
}

func (c *call) createLinks() *links.UseCase {
	vault := c.getVault(c.current)
	return links.New(vault.Links, vault.Editor, notepath.NewResolver(vault.Notes, vault.Files))
}

func (c *call) createArrange() *arrange.UseCase {
	vault := c.getVault(c.current)
	return arrange.New(vault.Arranger, vault.Problems)
}

func (c *call) createLibrary() *library.UseCase {
	vault := c.getVault(c.current)
	return library.New(vault.Files, vault.Notes, c.texts.Versions, c.texts.Texts, c.texts.Search)
}

func (c *call) createVaults() *vaults.UseCase {
	open := func(id domain.VaultID) vaults.Vault {
		vault := c.getVault(id)
		return vaults.Vault{Selector: vault.Selector, Notes: vault.Notes}
	}
	return vaults.New(c.current, c.list, open)
}

func (c *call) createQuery() *query.UseCase {
	return query.New(c.texts.Queries)
}
