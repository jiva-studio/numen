// Package hostclient builds the calls the plugin makes on the host: the vault, by identity, and the
// plugin's folder of the store of each vault.
package hostclient

import (
	"fmt"
	"os"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// ReportError writes a non-fatal error to stderr.
func ReportError(what string, err error) {
	if err == nil {
		return
	}
	fmt.Fprintf(os.Stderr, "views-flashcards-studio: %s: %v\n", what, err)
}

// Clients is what the use cases reach the host through.
type Clients struct {
	GetVault  func(domain.VaultID) ports.HostVault
	GetFolder func(domain.VaultID) ports.HostFolder
}

// NewFromEnv returns the clients of the host the environment names.
func NewFromEnv() (Clients, error) {
	client, err := host.NewHostFromEnv()
	if err != nil {
		return Clients{GetVault: nil, GetFolder: nil}, err
	}
	store, err := host.NewStoreClientFromEnv()
	if err != nil {
		return Clients{GetVault: nil, GetFolder: nil}, err
	}
	return newClients(client, store), nil
}

func newClients(client *host.Host, store *host.StoreClient) Clients {
	return Clients{
		GetVault: func(id domain.VaultID) ports.HostVault {
			on := client.With(id)
			return ports.HostVault{Files: on.Files, Writer: on.Files, Index: on.Vaults, Notes: on.Notes, Links: on.Links, Cache: on.Cache, Selector: on.Vaults}
		},
		GetFolder: func(id domain.VaultID) ports.HostFolder { return store.With(id) },
	}
}
