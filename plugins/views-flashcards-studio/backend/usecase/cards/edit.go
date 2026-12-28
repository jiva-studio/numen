package cards

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/edit"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

func newEdit(
	readers ports.VaultReaders, writers ports.VaultWriters, index edit.IndexUpdater, now ports.Clock, entropy ports.Entropy,
) (edit.Edit, func() error) {
	// edit.Files releases the write lock without an error, so the failures to release it are
	// collected here and returned by the second result.
	failures := &releaseFailures{mu: sync.Mutex{}, err: nil}
	return edit.Edit{
		Open: func(v domain.Vault) (edit.Files, error) {
			reader, err := readers.Open(v)
			if err != nil {
				return nil, err
			}
			writer, err := writers.Open(v)
			if err != nil {
				return nil, err
			}
			return files{reader: reader, writer: writer, writers: writers, vault: v, failures: failures}, nil
		},
		Index:           index,
		Clock:           now,
		Entropy:         format.NewEntropyReader(entropy),
		FileStat:        domain.FileStat{Path: "", Kind: "", Size: 0, ModTime: time.Time{}},
		ShouldOverwrite: false,
		Bound:           0,
		Baseline:        nil,
		KeepOther:       nil,
		GetProse:        nil,
	}, failures.getError
}

// files are the files of one vault, read and written through the ports.
type files struct {
	reader   ports.VaultReader
	writer   ports.VaultWriter
	writers  ports.VaultWriters
	vault    domain.Vault
	failures *releaseFailures
}

// releaseFailures joins the failures to release a write lock.
type releaseFailures struct {
	mu  sync.Mutex
	err error
}

func (r *releaseFailures) addError(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.err = errors.Join(r.err, err)
}

func (r *releaseFailures) getError() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

func (f files) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	return f.reader.StatFile(ctx, path)
}

func (f files) Read(ctx context.Context, path string) ([]byte, error) {
	return f.reader.Read(ctx, path)
}

func (f files) Write(ctx context.Context, path string, content []byte, stat domain.FileStat) (domain.FileStat, error) {
	return f.writer.Write(ctx, path, content, stat)
}

func (f files) Create(ctx context.Context, path string, content []byte) (domain.FileStat, error) {
	err := f.writer.Create(ctx, path, content)
	if errors.Is(err, ports.ErrAlreadyExists) {
		return domain.FileStat{}, errors.Join(ports.ErrStale, err)
	}
	if err != nil {
		return domain.FileStat{}, err
	}
	created, err := f.reader.StatFile(ctx, path)
	if err != nil {
		return domain.FileStat{}, err
	}
	created.Hash = domain.HashContent(content)
	return created, nil
}

func (f files) Lock(ctx context.Context) (func(), error) {
	release, err := f.writers.Lock(ctx, f.vault)
	if err != nil {
		return nil, err
	}
	return func() { f.failures.addError(release()) }, nil
}
