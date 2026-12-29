// Package syncdata lists the declared data of the vaults with its switches, and turns them on this device.
package syncdata

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Data lists the declared entries of a vault.
type Data interface {
	ListVaultData(ctx context.Context, id domain.VaultID) ([]host.VaultData, error)
}

// Switches reads and turns the switches of the declared data on this device.
type Switches interface {
	ReadSwitches(ctx context.Context) (map[vaultlink.DataKey]vaultlink.DataSwitch, error)
	SetSwitch(ctx context.Context, key vaultlink.DataKey, isOn bool) error
}

// Waker asks the sync loop for a pass over a vault.
type Waker interface {
	PassVault(vault domain.VaultID)
}

// Deps are what the use cases need.
type Deps struct {
	Host     ports.Host
	Data     Data
	Switches Switches
	Waker    Waker
}

// Entry is one declared entry, with its texts by language and whether it syncs on this device.
type Entry struct {
	Key          vaultlink.DataKey
	Titles       map[string]string
	Descriptions map[string]string
	IsOn         bool
}

// ListEntries reads the declarations from a vault, for the host lists them by vault.
type ListEntries struct{ deps Deps }

// NewListEntries returns the use case over the dependencies.
func NewListEntries(deps Deps) *ListEntries { return &ListEntries{deps: deps} }

// Execute returns the entries the core declares and then those of the plugins, none while the device has no vault.
// Every vault declares the same ones, so it reads them from the first vault that can be listed.
func (u *ListEntries) Execute(ctx context.Context) ([]Entry, error) {
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return nil, err
	}
	var listed []host.VaultData
	for _, vault := range vaults {
		if listed, err = u.deps.Data.ListVaultData(ctx, vault.ID); err == nil {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	switches, err := u.deps.Switches.ReadSwitches(ctx)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, len(listed))
	for i, one := range listed {
		key := vaultlink.DataKey{Owner: one.Owner, ID: one.ID}
		entries[i] = Entry{Key: key, Titles: one.Titles, Descriptions: one.Descriptions, IsOn: !switches[key].IsOff}
	}
	return entries, nil
}

// SetEntry turns a declared entry on or off for every vault of this device.
type SetEntry struct{ deps Deps }

// NewSetEntry returns the use case over the dependencies.
func NewSetEntry(deps Deps) *SetEntry { return &SetEntry{deps: deps} }

// Execute keeps the switch and asks for a pass over every vault. It removes no file, on this device or on the server.
func (u *SetEntry) Execute(ctx context.Context, key vaultlink.DataKey, isOn bool) error {
	if err := u.deps.Switches.SetSwitch(ctx, key, isOn); err != nil {
		return err
	}
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return err
	}
	for _, vault := range vaults {
		u.deps.Waker.PassVault(vault.ID)
	}
	return nil
}
