package vaultreader

import (
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// IdentifiedReaders opens a vault through Readers only when its folder carries a vault identity, and returns
// vault.ErrUnavailable when it carries none. Every vault on the list was given one when it was added.
type IdentifiedReaders struct {
	Readers vaultport.VaultReaders
	Options vaultconfig.Options
}

func (r IdentifiedReaders) Open(v domain.Vault) (vaultport.VaultReader, error) {
	_, ok, err := Identity{Options: r.Options}.GetVaultID(v.Path)
	if err != nil {
		return nil, fmt.Errorf("the identity of %s cannot be read: %w", v.Name, err)
	}
	if !ok {
		return nil, fmt.Errorf("%s at %s: %w", v.Name, v.Path, vault.ErrUnavailable)
	}
	return r.Readers.Open(v)
}
