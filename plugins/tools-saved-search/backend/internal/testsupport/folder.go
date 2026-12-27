package testsupport

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Folder keeps the files of the plugin in memory. New runners over the same folder read what the earlier ones wrote.
type Folder struct {
	mu    sync.Mutex
	files map[string][]byte
}

func NewFolder() *Folder {
	return &Folder{mu: sync.Mutex{}, files: map[string][]byte{}}
}

func (f *Folder) Read(ctx context.Context, name string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	content, isThere := f.files[name]
	if !isThere {
		return nil, host.ErrNotExist
	}
	return bytes.Clone(content), nil
}

// List returns the files sorted by name, as host.StoreReader declares.
func (f *Folder) List(ctx context.Context) ([]host.StoreFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	files := make([]host.StoreFile, 0, len(f.files))
	for _, name := range slices.Sorted(maps.Keys(f.files)) {
		files = append(files, host.StoreFile{Name: name, Size: int64(len(f.files[name]))})
	}
	return files, nil
}

func (f *Folder) Write(ctx context.Context, name string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[name] = bytes.Clone(content)
	return nil
}

func (f *Folder) Delete(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, name)
	return nil
}
