package testsupport

import (
	"context"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Vault keeps the files a test sets, and records the paths read. ReadRange is not implemented.
type Vault struct {
	host.FileReader
	*callErrors
	id    domain.VaultID
	mu    sync.Mutex
	files map[string]string
	reads []string
}

func newVault(id domain.VaultID) *Vault {
	return &Vault{FileReader: nil, callErrors: newCallErrors(), id: id, mu: sync.Mutex{}, files: map[string]string{}, reads: nil}
}

func (v *Vault) SetFile(path, content string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.files[path] = content
}

// RemoveFile makes the file one that is not there.
func (v *Vault) RemoveFile(path string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.files, path)
}

// ListReads returns the paths read, in order.
func (v *Vault) ListReads() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.reads)
}

func (v *Vault) GetVault(ctx context.Context) (domain.Vault, error) {
	if err := v.check(ctx, "GetVault", ""); err != nil {
		return domain.Vault{}, err
	}
	return domain.Vault{ID: v.id, Name: string(v.id), Path: "", ManagedBy: ""}, nil
}

func (v *Vault) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if err := v.check(ctx, "StatFile", path); err != nil {
		return domain.FileStat{}, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.getStat(path)
}

func (v *Vault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err := v.check(ctx, "Read", path); err != nil {
		return nil, domain.FileStat{}, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.reads = append(v.reads, path)
	stat, err := v.getStat(path)
	return []byte(v.files[path]), stat, err
}

func (v *Vault) getStat(path string) (domain.FileStat, error) {
	content, isThere := v.files[path]
	if !isThere {
		return domain.FileStat{}, host.ErrNotExist
	}
	var stat domain.FileStat
	stat.Path, stat.Size = path, int64(len(content))
	return stat, nil
}
