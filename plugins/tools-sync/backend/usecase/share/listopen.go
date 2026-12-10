package share

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

// VaultLister is satisfied by ports.Host.
type VaultLister interface {
	GetVaults(ctx context.Context) ([]domain.Vault, error)
}

// OpenShare is an open share and the vault it belongs to.
type OpenShare struct {
	VaultID domain.VaultID
	Root    domainshare.Root
}

// ListOpenShares lists the open shares of every vault of the installation.
type ListOpenShares struct {
	vaults VaultLister
	read   Reader
}

// NewListOpenShares returns the use case over the dependencies and the vaults to list.
func NewListOpenShares(deps Deps, vaults VaultLister) *ListOpenShares {
	return &ListOpenShares{vaults: vaults, read: deps.Reader}
}

// Execute returns the shares that are not closed, vault by vault in the order of the vaults.
func (u *ListOpenShares) Execute(ctx context.Context) ([]OpenShare, error) {
	vaults, err := u.vaults.GetVaults(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]domain.VaultID, 0, len(vaults))
	for _, vault := range vaults {
		ids = append(ids, vault.ID)
	}
	read, err := u.read.ReadVaults(ctx, ids)
	if err != nil {
		return nil, err
	}
	open := []OpenShare{}
	for _, vault := range vaults {
		for _, root := range read[vault.ID] {
			if !root.IsClosed {
				open = append(open, OpenShare{VaultID: vault.ID, Root: root})
			}
		}
	}
	return open, nil
}
