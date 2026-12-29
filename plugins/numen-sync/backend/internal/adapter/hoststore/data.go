package hoststore

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

const dataFile = "data.json"

type dataDocument struct {
	Masks           []string `json:"masks,omitempty"`
	IsListingNeeded bool     `json:"isListingNeeded,omitempty"`
}

// ReadDataEntries returns which declared entries of the vault sync.
func (s *Progress) ReadDataEntries(ctx context.Context, id domain.VaultID) (vaultlink.DataEntries, error) {
	var document dataDocument
	if _, err := s.state.read(ctx, id, dataFile, &document); err != nil {
		return vaultlink.DataEntries{}, err
	}
	return vaultlink.DataEntries{Masks: document.Masks, IsListingNeeded: document.IsListingNeeded}, nil
}

// WriteDataEntries replaces which declared entries of the vault sync.
func (s *Progress) WriteDataEntries(ctx context.Context, id domain.VaultID, entries vaultlink.DataEntries) error {
	return s.state.write(ctx, id, dataFile, dataDocument{Masks: entries.Masks, IsListingNeeded: entries.IsListingNeeded})
}

// Lister lists the files of the service folder a vault declares as its data.
type Lister interface {
	ListVaultData(ctx context.Context, id domain.VaultID) ([]host.VaultData, error)
}

// VaultData is the declared files as the host lists them, with what the sync keeps of them.
type VaultData struct {
	Lister
	*Progress
}
