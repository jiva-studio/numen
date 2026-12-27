package testsupport

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// VaultList is the list of vaults the host returns.
type VaultList []host.VaultEntry

func NewVaultList(ids ...domain.VaultID) VaultList {
	list := make(VaultList, 0, len(ids))
	for _, id := range ids {
		list = append(list, host.VaultEntry{Vault: domain.Vault{ID: id}, IsMissing: false})
	}
	return list
}

func (l VaultList) GetVaultList(ctx context.Context) ([]host.VaultEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return l, nil
}
