package testsupport

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

type vaultFile struct {
	content []byte
	stat    domain.FileStat
}

// Vault keeps the files a test sets. The time of a file is one second after the time of the file set before it. The
// paths read are recorded. ReadRange is not implemented.
type Vault struct {
	host.FileReader
	*callErrors
	id    domain.VaultID
	mu    sync.Mutex
	files map[string]vaultFile
	last  time.Time
	reads []string
}

func NewVault(id domain.VaultID) *Vault {
	return &Vault{
		FileReader: nil, callErrors: newCallErrors(), id: id, mu: sync.Mutex{},
		files: map[string]vaultFile{}, last: time.Unix(1_700_000_000, 0), reads: nil,
	}
}

func (v *Vault) SetFile(path string, content []byte) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.last = v.last.Add(time.Second)
	var stat domain.FileStat
	stat.Path, stat.Size, stat.ModTime = path, int64(len(content)), v.last
	v.files[path] = vaultFile{content: content, stat: stat}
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
	file, err := v.getFile(path)
	return file.stat, err
}

func (v *Vault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err := v.check(ctx, "Read", path); err != nil {
		return nil, domain.FileStat{}, err
	}
	file, err := v.getFile(path)
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.reads = append(v.reads, path)
	return slices.Clone(file.content), file.stat, nil
}

func (v *Vault) getFile(path string) (vaultFile, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	file, isThere := v.files[path]
	if !isThere {
		return vaultFile{}, host.ErrNotExist
	}
	return file, nil
}
