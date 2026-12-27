// Package testsupport holds the stubs of the host the tests of the archive are built with.
package testsupport

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Folder keeps the files of one vault in memory. A second archive over the same folder reads what the first wrote.
// Like every call to the host, a call with a canceled context returns the error of the context.
type Folder struct {
	mu    sync.Mutex
	files map[string][]byte
	errs  map[string]error
}

func NewFolder() *Folder {
	return &Folder{mu: sync.Mutex{}, files: map[string][]byte{}, errs: map[string]error{}}
}

// SetError makes every call on the file return err, and nil ends that.
func (f *Folder) SetError(name string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.errs[name] = err
}

func (f *Folder) getError(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return f.errs[name]
}

func (f *Folder) Read(ctx context.Context, name string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.getError(ctx, name); err != nil {
		return nil, err
	}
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
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.getError(ctx, name); err != nil {
		return err
	}
	f.files[name] = bytes.Clone(content)
	return nil
}

func (f *Folder) Delete(ctx context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.getError(ctx, name); err != nil {
		return err
	}
	delete(f.files, name)
	return nil
}
