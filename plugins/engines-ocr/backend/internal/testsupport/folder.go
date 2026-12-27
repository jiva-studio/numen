package testsupport

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Folder keeps the files of the plugin by name. The plugin appends to no file and renames none, so Append and Rename
// are not implemented.
type Folder struct {
	host.StoreWriter
	*callErrors
	mu    sync.Mutex
	files map[string][]byte
}

func newFolder() *Folder {
	return &Folder{StoreWriter: nil, callErrors: newCallErrors(), mu: sync.Mutex{}, files: map[string][]byte{}}
}

func (f *Folder) SetFile(name, content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[name] = []byte(content)
}

// GetFile returns the content of the file, empty when it is not there.
func (f *Folder) GetFile(name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.files[name])
}

// ListNames returns the names of the files, sorted.
func (f *Folder) ListNames() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(maps.Keys(f.files))
}

func (f *Folder) List(ctx context.Context) ([]host.StoreFile, error) {
	if err := f.check(ctx, "List", ""); err != nil {
		return nil, err
	}
	var files []host.StoreFile
	for _, name := range f.ListNames() {
		files = append(files, host.StoreFile{Name: name, Size: int64(len(f.GetFile(name)))})
	}
	return files, nil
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

func (f *Folder) Delete(ctx context.Context, name string) error {
	if err := f.check(ctx, "Delete", name); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, name)
	return nil
}
