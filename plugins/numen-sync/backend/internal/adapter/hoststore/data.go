package hoststore

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

const dataFile = "data.json"

type dataDocument struct {
	Masks           []string              `json:"masks,omitempty"`
	Sources         map[string]dataSource `json:"sources,omitempty"`
	IsListingNeeded bool                  `json:"isListingNeeded,omitempty"`
}

type dataSource struct {
	Owner string `json:"owner,omitempty"`
	ID    string `json:"id"`
	Offs  int    `json:"offs,omitempty"`
}

// ReadDataEntries returns which declared entries of the vault sync.
func (s *Progress) ReadDataEntries(ctx context.Context, id domain.VaultID) (vaultlink.DataEntries, error) {
	var document dataDocument
	if _, err := s.state.read(ctx, id, dataFile, &document); err != nil {
		return vaultlink.DataEntries{}, err
	}
	entries := vaultlink.DataEntries{Masks: document.Masks, Sources: nil, IsListingNeeded: document.IsListingNeeded}
	for mask, one := range document.Sources {
		if entries.Sources == nil {
			entries.Sources = map[string]vaultlink.DataSource{}
		}
		entries.Sources[mask] = vaultlink.DataSource{Key: vaultlink.DataKey{Owner: one.Owner, ID: one.ID}, Offs: one.Offs}
	}
	return entries, nil
}

// WriteDataEntries replaces which declared entries of the vault sync.
func (s *Progress) WriteDataEntries(ctx context.Context, id domain.VaultID, entries vaultlink.DataEntries) error {
	sources := make(map[string]dataSource, len(entries.Sources))
	for mask, one := range entries.Sources {
		sources[mask] = dataSource{Owner: one.Key.Owner, ID: one.Key.ID, Offs: one.Offs}
	}
	document := dataDocument{Masks: entries.Masks, Sources: sources, IsListingNeeded: entries.IsListingNeeded}
	return s.state.write(ctx, id, dataFile, document)
}

// Lister lists the files of the service folder a vault declares as its data.
type Lister interface {
	ListVaultData(ctx context.Context, id domain.VaultID) ([]host.VaultData, error)
}

// Switches reads which declared entries are turned off on this device.
type Switches interface {
	ReadSwitches(ctx context.Context) (map[vaultlink.DataKey]vaultlink.DataSwitch, error)
}

// VaultData is the declared files as the host lists them, with what the sync keeps of them.
type VaultData struct {
	Lister
	Switches
	*Progress
}
