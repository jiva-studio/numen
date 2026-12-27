package testsupport

import (
	"bytes"
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Folder keeps the files of the plugin by name. The plugin only reads and writes whole files, so the other calls of
// the store are not implemented.
type Folder struct {
	host.StoreWriter
	*callErrors
	mu    sync.Mutex
	files map[string][]byte
}

func newFolder() *Folder {
	return &Folder{StoreWriter: nil, callErrors: newCallErrors(), mu: sync.Mutex{}, files: map[string][]byte{}}
}

func (f *Folder) Read(ctx context.Context, name string) ([]byte, error) {
	if err := f.check(ctx, "Read", name); err != nil {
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

func (f *Folder) Write(ctx context.Context, name string, content []byte) error {
	if err := f.check(ctx, "Write", name); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[name] = bytes.Clone(content)
	return nil
}
