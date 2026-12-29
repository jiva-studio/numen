// Package textfake holds the enabled plugins, the files of a vault and the clock in memory, for tests that build the real use
// cases of the text versions.
package textfake

import (
	"bytes"
	"context"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// Plugins is the plugins switched on.
type Plugins []string

func (p Plugins) IsEnabled(pluginID string) bool { return slices.Contains(p, pluginID) }

// Readers opens a vault whose files are the map.
type Readers map[string][]byte

func (r Readers) Open(domain.Vault) (vaultport.VaultReader, error) { return reader{files: r}, nil }

type reader struct {
	vaultport.VaultReader
	files Readers
}

func (r reader) Read(_ context.Context, path string) ([]byte, error) {
	raw, ok := r.files[path]
	if !ok {
		return nil, edit.ErrNotExist
	}
	return raw, nil
}

func (r reader) Open(_ context.Context, path string) (io.ReadSeekCloser, error) {
	raw, ok := r.files[path]
	if !ok {
		return nil, edit.ErrNotExist
	}
	return memoryFile{bytes.NewReader(raw)}, nil
}

func (r reader) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	raw, ok := r.files[path]
	if !ok {
		return domain.FileStat{}, edit.ErrNotExist
	}
	return domain.FileStat{
		Path: path, Kind: domain.KindFile, Size: int64(len(raw)), ModTime: time.Date(2026, 2, 1, 8, 0, 0, 0, time.UTC),
	}, nil
}

// memoryFile is a file stored in memory, with nothing to release.
type memoryFile struct{ *bytes.Reader }

func (memoryFile) Close() error { return nil }

// SteppingClock is a clock that moves a minute at every reading.
type SteppingClock struct {
	mu  sync.Mutex
	now time.Time
}

func NewSteppingClock() *SteppingClock {
	return &SteppingClock{now: time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)}
}

func (c *SteppingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Minute)
	return c.now
}
