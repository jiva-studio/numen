// Package catalog lists the synced vaults of the account, connects a local vault to one and keeps its name.
package catalog

import (
	"context"
	"encoding/hex"
	"errors"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog/cataloglog"
)

var (
	// ErrInvalidCatalog means the catalog of the server is not a signed, unbroken log of the devices of the account.
	ErrInvalidCatalog = vaultlink.ErrInvalidCatalog
	// ErrUnknownRemoteVault means the account has no synced vault of the id.
	ErrUnknownRemoteVault = vaultlink.ErrUnknownRemoteVault
	// ErrCopyOfConnectedVault means a vault is a copy of a folder that is connected already.
	ErrCopyOfConnectedVault = errors.New("a copy of a connected vault")
	// errAlreadyConnected means the vault is connected.
	errAlreadyConnected = errors.New("the vault is connected already")
	// ErrCatalogBusy is cataloglog.ErrCatalogBusy: other devices appended to the catalog first, every time.
	ErrCatalogBusy = cataloglog.ErrCatalogBusy
	// errUnknownMode means a vault is to be connected in a way that is not known.
	errUnknownMode = errors.New("the mode of the connection is not known")
)

// Deps are what the use cases of the catalog need. The use cases take the crypto and the identity of the catalog
// log.
type Deps struct {
	Log        cataloglog.Deps
	Host       ports.Host
	State      ports.Links
	Cloud      ports.CloudVaults
	Challenges ports.DeleteChallenges
	Forget     ports.Forgetter
	Health     ports.Health
	Random     io.Reader
	Locker     ports.VaultLocker
}

func readLinks(ctx context.Context, host ports.Host, state ports.Links) (map[domain.VaultID]vaultlink.Link, error) {
	vaults, err := host.GetVaults(ctx)
	if err != nil {
		return nil, err
	}
	links := map[domain.VaultID]vaultlink.Link{}
	for _, vault := range vaults {
		link, err := state.ReadLink(ctx, vault.ID)
		if errors.Is(err, vaultlink.ErrNotConnected) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if link.Kind == vaultlink.KindReceived {
			continue
		}
		links[vault.ID] = link
	}
	return links, nil
}

// ListRemoteVaults lists the synced vaults of the account.
type ListRemoteVaults struct {
	log   *cataloglog.Log
	host  ports.Host
	state ports.Links
	cloud ports.CloudVaults
}

// NewListRemoteVaults returns the use case over the dependencies.
func NewListRemoteVaults(deps Deps) *ListRemoteVaults {
	return &ListRemoteVaults{log: cataloglog.NewLog(deps.Log), host: deps.Host, state: deps.State, cloud: deps.Cloud}
}

// Execute returns the synced vaults with the last name of each and whether a vault of this device is
// connected to it.
func (u *ListRemoteVaults) Execute(ctx context.Context) ([]vaultlink.RemoteVault, error) {
	vaults, err := u.log.ListVaults(ctx)
	if err != nil {
		return nil, err
	}
	links, err := readLinks(ctx, u.host, u.state)
	if err != nil {
		return nil, err
	}
	connected := map[string]bool{}
	for _, link := range links {
		connected[link.RemoteVaultID] = true
	}
	usage, err := u.readUsage(ctx)
	if err != nil {
		return nil, err
	}
	listed := make([]vaultlink.RemoteVault, 0, len(vaults))
	for _, one := range vaults {
		if one.Body.Removed {
			continue
		}
		id := hex.EncodeToString(one.VaultID)
		listed = append(listed, vaultlink.RemoteVault{RemoteID: id, Name: one.Body.Name, IsConnected: connected[id], SizeBytes: usage[id]})
	}
	return listed, nil
}

func (u *ListRemoteVaults) readUsage(ctx context.Context) (map[string]uint64, error) {
	rows, err := u.cloud.GetUsage(ctx)
	if err != nil {
		return nil, err
	}
	usage := make(map[string]uint64, len(rows))
	for _, row := range rows {
		usage[hex.EncodeToString(row.VaultID)] = row.UsedBytes
	}
	return usage, nil
}
