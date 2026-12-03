// Package listdownloads lists the downloads of files of the vaults that were started and not finished.
package listdownloads

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the use case needs. GetReceivedBytes reads how many bytes of a file a stored header and the next
// chunk stand for.
type Deps struct {
	Host             ports.Host
	Entries          ports.DownloadEntries
	GetReceivedBytes func(header []byte, nextChunk uint64) int64
}

// Download is the download of one file of a vault: the bytes that came and the size of the file, 0 when the vault does
// not list the file as absent.
type Download struct {
	Vault domain.VaultID
	Path  string
	Bytes int64
	Total int64
}

// ListDownloads lists the downloads that were started and not finished.
type ListDownloads struct{ deps Deps }

// NewListDownloads returns the use case over the dependencies.
func NewListDownloads(deps Deps) *ListDownloads { return &ListDownloads{deps: deps} }

// Execute lists the downloads of every vault with the bytes that came and the size of each file.
func (u *ListDownloads) Execute(ctx context.Context) ([]Download, error) {
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return nil, err
	}
	listed := []Download{}
	for _, vault := range vaults {
		kept, err := u.listVault(ctx, vault.ID)
		if err != nil {
			return nil, err
		}
		listed = append(listed, kept...)
	}
	return listed, nil
}

func (u *ListDownloads) listVault(ctx context.Context, id domain.VaultID) ([]Download, error) {
	entries, err := u.deps.Entries.ReadDownloads(ctx, id)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	absent, err := u.deps.Host.GetAbsent(id).ListAbsentFiles(ctx)
	if err != nil {
		return nil, err
	}
	sizes := map[string]int64{}
	for _, file := range absent {
		sizes[file.Path] = file.Size
	}
	listed := make([]Download, 0, len(entries))
	for _, entry := range entries {
		listed = append(listed, Download{Vault: id, Path: entry.Path, Bytes: u.deps.GetReceivedBytes(entry.Header, entry.NextChunk), Total: sizes[entry.Path]})
	}
	return listed, nil
}
