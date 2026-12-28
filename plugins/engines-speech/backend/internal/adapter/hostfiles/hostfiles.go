// Package hostfiles reads the recordings of the vaults and names the shown vault through the clients of the host.
package hostfiles

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Vault is what the plugin reads of a vault: its files and its name.
type Vault interface {
	Read(ctx context.Context, path string) ([]byte, domain.FileStat, error)
	GetVault(ctx context.Context) (domain.Vault, error)
}

// Files reads the files of the vaults getVault returns, the shown vault for an empty id.
type Files struct {
	getVault func(domain.VaultID) Vault
}

// New reads through getVault, which returns the shown vault for an empty id.
func New(getVault func(domain.VaultID) Vault) Files {
	return Files{getVault: getVault}
}

// NewFromHost returns the files of the vaults of the host.
func NewFromHost(client *host.Host) Files {
	return New(func(id domain.VaultID) Vault {
		return vault{files: client.Files.With(id), vaults: client.Vaults.With(id)}
	})
}

// ReadFile returns the file whole, since the host gives ranges of text files only.
func (f Files) ReadFile(ctx context.Context, vault domain.VaultID, path string) ([]byte, error) {
	raw, _, err := f.getVault(vault).Read(ctx, path)
	return raw, err
}

// GetShownVaultID names the vault a command without a vault runs in.
func (f Files) GetShownVaultID(ctx context.Context) (domain.VaultID, error) {
	shown, err := f.getVault("").GetVault(ctx)
	return shown.ID, err
}

// vault reads a vault through its file client and names it through its vault client.
type vault struct {
	files  *host.FileClient
	vaults *host.VaultClient
}

func (v vault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	return v.files.Read(ctx, path)
}

func (v vault) GetVault(ctx context.Context) (domain.Vault, error) {
	return v.vaults.GetVault(ctx)
}
