// Package fetchprogress tells how far the running download of a file has come.
package fetchprogress

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Runs knows the downloads that run.
type Runs interface {
	GetProgress(vault domain.VaultID, path string) (ports.FetchProgress, bool)
}

// Deps are what the use case needs. GetReceivedBytes reads how many bytes of a file a stored header and the next
// chunk stand for.
type Deps struct {
	Runs             Runs
	Entries          ports.DownloadEntries
	GetReceivedBytes func(header []byte, nextChunk uint64) int64
}

// Progress is how far a download has come. IsKnown is false when no download of the file runs.
type Progress struct {
	IsKnown    bool
	BytesDone  int64
	BytesTotal int64
}

// GetFetchProgress counts a staged download by the entries of its vault, so its bytes are not those the run holds.
type GetFetchProgress struct{ deps Deps }

// NewGetFetchProgress returns the use case over the dependencies.
func NewGetFetchProgress(deps Deps) *GetFetchProgress { return &GetFetchProgress{deps: deps} }

// Execute returns how many bytes of the running download of the file at the path of the vault have come. A staged
// download counts the bytes of its entry, up to the size of the file.
func (u *GetFetchProgress) Execute(ctx context.Context, vault domain.VaultID, path string) (Progress, error) {
	running, isRunning := u.deps.Runs.GetProgress(vault, path)
	if !isRunning {
		return Progress{IsKnown: false, BytesDone: 0, BytesTotal: 0}, nil
	}
	done := running.Bytes
	if running.IsStaged {
		staged, err := u.getStagedBytes(ctx, running.Vault, path)
		if err != nil {
			return Progress{IsKnown: false, BytesDone: 0, BytesTotal: 0}, err
		}
		done = min(staged, running.Total)
	}
	return Progress{IsKnown: true, BytesDone: done, BytesTotal: running.Total}, nil
}

func (u *GetFetchProgress) getStagedBytes(ctx context.Context, id domain.VaultID, path string) (int64, error) {
	entries, err := u.deps.Entries.ReadDownloads(ctx, id)
	if err != nil {
		return 0, err
	}
	for _, entry := range entries {
		if entry.Path == path {
			return u.deps.GetReceivedBytes(entry.Header, entry.NextChunk), nil
		}
	}
	return 0, nil
}
