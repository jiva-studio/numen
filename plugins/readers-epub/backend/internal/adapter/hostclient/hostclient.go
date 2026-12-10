// Package hostclient reaches the vault, the text versions, the plugin's store and the work queue through
// the clients of the host.
package hostclient

import (
	"context"
	"fmt"
	"os"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/usecase/texts"
)

// vaultFiles reads the files of a vault through the reader of its file client, and its name through the selector of its vault client.
type vaultFiles struct {
	host.FileReader
	host.VaultSelector
}

// Host is the clients of the host the plugin works through.
type Host struct {
	vaults *host.Host
	texts  *host.TextClient
	store  *host.StoreClient
	queue  host.Queue
}

// OpenFromEnv connects to the host the environment of the plugin process names.
func OpenFromEnv() (*Host, error) {
	textClient, err := host.NewTextClientFromEnv()
	if err != nil {
		return nil, err
	}
	store, err := host.NewStoreClientFromEnv()
	if err != nil {
		return nil, err
	}
	vaults, err := host.NewHostFromEnv()
	if err != nil {
		return nil, err
	}
	queue, err := host.NewQueueClientFromEnv()
	if err != nil {
		return nil, err
	}
	return &Host{vaults: vaults, texts: textClient, store: store, queue: queue}, nil
}

func (h *Host) OpenFiles(id domain.VaultID) host.FileReader {
	return h.vaults.Files.With(id)
}

// OpenVault returns the files and the name of a vault.
func (h *Host) OpenVault(id domain.VaultID) texts.Vault {
	return vaultFiles{h.vaults.Files.With(id), h.vaults.Vaults.With(id)}
}

func (h *Host) OpenTexts(id domain.VaultID) host.TextVersions {
	return h.texts.With(id)
}

// OpenStore returns the plugin's store in a vault.
func (h *Host) OpenStore(id domain.VaultID) host.StoreWriter {
	return h.store.With(id)
}

func (h *Host) GetQueue() host.Queue {
	return h.queue
}

// ReportError writes a background failure of the plugin to standard error.
func (*Host) ReportError(what string, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "readers-epub: %s: %v\n", what, err)
	}
}

// OpenFeed returns the file change feed of a vault and the plugin's store folder of it.
func (h *Host) OpenFeed(id domain.VaultID) texts.Feed {
	return texts.Feed{Changes: h.vaults.Files.With(id), Store: h.store.With(id)}
}

func (h *Host) GetShownVault(ctx context.Context) (domain.Vault, error) {
	return h.vaults.Vaults.GetVault(ctx)
}
