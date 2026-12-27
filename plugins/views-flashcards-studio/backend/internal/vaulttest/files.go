package vaulttest

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// files reads and writes the files of a vault in a folder of the test.
type files struct {
	calls     *calls
	root      string
	mu        sync.Mutex
	locked    chan struct{}
	writeErrs map[string]error
	scanned   []string
}

func newFiles(on *calls, root string) *files {
	return &files{
		calls: on, root: root, mu: sync.Mutex{}, locked: make(chan struct{}, 1), writeErrs: map[string]error{}, scanned: nil,
	}
}

func (f *files) resolve(path string) (string, error) {
	local := filepath.FromSlash(path)
	if !filepath.IsLocal(local) {
		return "", host.ErrOutside
	}
	return filepath.Join(f.root, local), nil
}

func (f *files) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if err := f.calls.check(ctx, "StatFile"); err != nil {
		return domain.FileStat{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stat(path)
}

func (f *files) stat(path string) (domain.FileStat, error) {
	target, err := f.resolve(path)
	if err != nil {
		return domain.FileStat{}, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return domain.FileStat{}, err
	}
	if info.IsDir() {
		return domain.FileStat{}, host.ErrIsFolder
	}
	content, err := os.ReadFile(target)
	if err != nil {
		return domain.FileStat{}, err
	}
	kind := domain.KindFile
	if strings.HasSuffix(path, domain.NoteExtension) {
		kind = domain.KindNote
	}
	return domain.FileStat{
		Path: path, Kind: kind, Size: info.Size(), ModTime: info.ModTime(), FileID: 0,
		Hash: domain.HashContent(content), Version: 0, IsAbsent: false,
	}, nil
}

func (f *files) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err := f.calls.check(ctx, "Read"); err != nil {
		return nil, domain.FileStat{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	target, err := f.resolve(path)
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	stat, err := f.stat(path)
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	content, err := os.ReadFile(target)
	return content, stat, err
}

// ReadRange returns no text: no use case of the plugin reads a part of a file.
func (f *files) ReadRange(ctx context.Context, _ string, _, _ int) (host.FileRange, error) {
	return host.FileRange{}, f.calls.check(ctx, "ReadRange")
}

// Write returns host.ErrStale when the content differs from the one the baseline has the hash of.
func (f *files) Write(
	ctx context.Context, path string, content []byte, baseline domain.FileStat,
) (domain.FileStat, error) {
	if err := f.calls.check(ctx, "Write"); err != nil {
		return domain.FileStat{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.writeErrs[path]; err != nil {
		return domain.FileStat{}, err
	}
	target, err := f.resolve(path)
	if err != nil {
		return domain.FileStat{}, err
	}
	now, err := f.stat(path)
	if err != nil {
		return domain.FileStat{}, err
	}
	if !baseline.IsZero() && now.Hash != baseline.Hash {
		return domain.FileStat{}, host.ErrStale
	}
	if err := os.WriteFile(target, content, 0o600); err != nil {
		return domain.FileStat{}, err
	}
	return f.stat(path)
}

func (f *files) Create(ctx context.Context, path string, content []byte) error {
	if err := f.calls.check(ctx, "Create"); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	target, err := f.resolve(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return host.ErrAlreadyExists
	}
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	return errors.Join(err, file.Close())
}

func (f *files) Lock(ctx context.Context) (func() error, error) {
	if err := f.calls.check(ctx, "Lock"); err != nil {
		return nil, err
	}
	select {
	case f.locked <- struct{}{}:
		return func() error {
			<-f.locked
			return nil
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Scan records the paths. The notes of the index stay the ones the test gives.
func (f *files) Scan(ctx context.Context, paths []string) error {
	if err := f.calls.check(ctx, "Scan"); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scanned = append(f.scanned, paths...)
	return nil
}
