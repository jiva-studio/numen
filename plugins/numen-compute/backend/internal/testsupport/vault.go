package testsupport

import (
	"context"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Vault keeps the files a test sets, and records the paths read.
type Vault struct {
	*callErrors
	id    domain.VaultID
	mu    sync.Mutex
	files map[string]string
	reads []string
}

func newVault(id domain.VaultID) *Vault {
	return &Vault{callErrors: newCallErrors(), id: id, mu: sync.Mutex{}, files: map[string]string{}, reads: nil}
}

func (v *Vault) SetFile(path, content string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.files[path] = content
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

func (v *Vault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err := v.check(ctx, "Read", path); err != nil {
		return nil, domain.FileStat{}, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.reads = append(v.reads, path)
	content, isThere := v.files[path]
	if !isThere {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return []byte(content), domain.FileStat{}, nil
}
