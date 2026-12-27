package resolveconflict_test

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// vaultStub is a map of files and a store folder, with the errors a test sets for the calls of the use case. A
// placement has no rule: it writes over any file at the path, and a test reads the hash and the baseline it was given.
// missingErr is the error of StatFile for a path without a file, ErrNotExist when nil. change edits what a read returns.
type vaultStub struct {
	ports.Host

	mu     sync.Mutex
	files  map[string]string
	staged map[string]string

	statErrs   map[string]error
	missingErr error
	readErr    error
	writeErr   error
	appendErr  error
	placeErr   error
	change     func(read *host.ByteRange)

	stats   []string
	lengths []int64
	places  []placement
}

type placement struct {
	path, hash string
	baseline   *domain.FileStat
}

func newVaultStub() *vaultStub {
	return &vaultStub{files: map[string]string{}, staged: map[string]string{}, statErrs: map[string]error{}}
}

func (v *vaultStub) put(path, content string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.files[path] = content
}

func (v *vaultStub) remove(path string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.files, path)
}

func (v *vaultStub) get(path string) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	content, isThere := v.files[path]
	return content, isThere
}

func getStat(path, content string) domain.FileStat {
	return domain.FileStat{
		Path: path, Size: int64(len(content)), ModTime: time.Date(2026, time.November, 23, 8, 0, 0, 0, time.UTC), Hash: note.Hash([]byte(content)),
	}
}

func (v *vaultStub) GetFiles(domain.VaultID) ports.Files         { return stubFiles{vault: v} }
func (v *vaultStub) GetTransfers(domain.VaultID) ports.Transfers { return stubTransfers{vault: v} }
func (v *vaultStub) Store(domain.VaultID) ports.Store            { return stubStore{vault: v} }

type stubFiles struct {
	ports.Files
	vault *vaultStub
}

func (f stubFiles) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if err := ctx.Err(); err != nil {
		return domain.FileStat{}, err
	}
	f.vault.mu.Lock()
	defer f.vault.mu.Unlock()
	f.vault.stats = append(f.vault.stats, path)
	if err := f.vault.statErrs[path]; err != nil {
		return domain.FileStat{}, err
	}
	if content, isThere := f.vault.files[path]; isThere {
		return getStat(path, content), nil
	}
	if f.vault.missingErr != nil {
		return domain.FileStat{}, f.vault.missingErr
	}
	return domain.FileStat{}, host.ErrNotExist
}

type stubTransfers struct {
	ports.Transfers
	vault *vaultStub
}

func (t stubTransfers) ReadBytes(ctx context.Context, path string, start, length int64) (host.ByteRange, error) {
	if err := ctx.Err(); err != nil {
		return host.ByteRange{}, err
	}
	t.vault.mu.Lock()
	defer t.vault.mu.Unlock()
	t.vault.lengths = append(t.vault.lengths, length)
	if t.vault.readErr != nil {
		return host.ByteRange{}, t.vault.readErr
	}
	content, isThere := t.vault.files[path]
	if !isThere {
		return host.ByteRange{}, host.ErrNotExist
	}
	read := host.ByteRange{Stat: getStat(path, content), Content: []byte(content[start:min(start+length, int64(len(content)))])}
	if t.vault.change != nil {
		t.vault.change(&read)
	}
	return read, nil
}

func (t stubTransfers) PlaceFile(ctx context.Context, name, path, expectedHash string, baseline *domain.FileStat) (domain.FileStat, error) {
	if err := ctx.Err(); err != nil {
		return domain.FileStat{}, err
	}
	t.vault.mu.Lock()
	defer t.vault.mu.Unlock()
	t.vault.places = append(t.vault.places, placement{path: path, hash: expectedHash, baseline: baseline})
	if t.vault.placeErr != nil {
		return domain.FileStat{}, t.vault.placeErr
	}
	content, isStaged := t.vault.staged[name]
	if !isStaged {
		return domain.FileStat{}, host.ErrNotExist
	}
	delete(t.vault.staged, name)
	t.vault.files[path] = content
	return getStat(path, content), nil
}

type stubStore struct {
	ports.Store
	vault *vaultStub
}

func (s stubStore) Write(ctx context.Context, name string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.vault.mu.Lock()
	defer s.vault.mu.Unlock()
	if s.vault.writeErr != nil {
		return s.vault.writeErr
	}
	s.vault.staged[name] = string(content)
	return nil
}

func (s stubStore) Append(ctx context.Context, name string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.vault.mu.Lock()
	defer s.vault.mu.Unlock()
	if s.vault.appendErr != nil {
		return s.vault.appendErr
	}
	s.vault.staged[name] += string(content)
	return nil
}

func (s stubStore) Delete(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.vault.mu.Lock()
	defer s.vault.mu.Unlock()
	delete(s.vault.staged, name)
	return nil
}
