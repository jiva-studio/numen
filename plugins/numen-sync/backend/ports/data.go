package ports

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

// Data lists the files of the service folder a vault declares as its data, and keeps which entries of them sync.
type Data interface {
	ReadSwitches(ctx context.Context) (map[vaultlink.DataKey]vaultlink.DataSwitch, error)
	ListVaultData(ctx context.Context, id domain.VaultID) ([]host.VaultData, error)
	ReadDataEntries(ctx context.Context, id domain.VaultID) (vaultlink.DataEntries, error)
	WriteDataEntries(ctx context.Context, id domain.VaultID, entries vaultlink.DataEntries) error
}
