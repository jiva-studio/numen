package testsupport

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Folder keeps the files of the plugin by name.
type Folder struct {
	*callErrors
	mu    sync.Mutex
	files map[string][]byte
}

func NewFolder() *Folder {
	return &Folder{callErrors: newCallErrors(), mu: sync.Mutex{}, files: map[string][]byte{}}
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

// List returns the files in the order of their names.
func (f *Folder) List(ctx context.Context) ([]host.StoreFile, error) {
	if err := f.check(ctx, "List", ""); err != nil {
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
	if err := f.check(ctx, "Write", name); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[name] = bytes.Clone(content)
	return nil
}

func (f *Folder) Append(ctx context.Context, name string, content []byte) error {
	if err := f.check(ctx, "Append", name); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[name] = append(f.files[name], content...)
	return nil
}

// Delete deletes the file, and nothing for a name with no file.
func (f *Folder) Delete(ctx context.Context, name string) error {
	if err := f.check(ctx, "Delete", name); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, name)
	return nil
}

func (f *Folder) Rename(ctx context.Context, from, to string) error {
	if err := f.check(ctx, "Rename", from); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	content, isThere := f.files[from]
	if !isThere {
		return host.ErrNotExist
	}
	delete(f.files, from)
	f.files[to] = content
	return nil
}
