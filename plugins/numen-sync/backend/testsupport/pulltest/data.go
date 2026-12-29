package pulltest

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

// Data is the declared entries of the vault of a world, and which of them sync.
type Data struct {
	Entries  []host.VaultData
	Kept     vaultlink.DataEntries
	Switches map[vaultlink.DataKey]vaultlink.DataSwitch
	ListErr  error
}

func (f *Data) ReadSwitches(context.Context) (map[vaultlink.DataKey]vaultlink.DataSwitch, error) {
	return f.Switches, nil
}

func (f *Data) ListVaultData(context.Context, domain.VaultID) ([]host.VaultData, error) {
	return f.Entries, f.ListErr
}

func (f *Data) ReadDataEntries(context.Context, domain.VaultID) (vaultlink.DataEntries, error) {
	return f.Kept, nil
}

func (f *Data) WriteDataEntries(_ context.Context, _ domain.VaultID, entries vaultlink.DataEntries) error {
	f.Kept = entries
	return nil
}
