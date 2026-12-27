package testsupport

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
)

// Vault keeps the text of the notes by path and reads the type of a note from its text. The plugin takes no lock, so
// Lock is not implemented.
type Vault struct {
	host.FileWriter
	*callErrors
	id    domain.VaultID
	mu    sync.Mutex
	notes map[string]string
	scans [][]string
}

func NewVault(id domain.VaultID) *Vault {
	return &Vault{FileWriter: nil, callErrors: newCallErrors(), id: id, mu: sync.Mutex{}, notes: map[string]string{}, scans: nil}
}

// WriteFile puts the note in the vault, or replaces it.
func (v *Vault) WriteFile(path, content string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.notes[path] = content
}

func (v *Vault) Remove(path string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.notes, path)
}

// ReadContent returns the text of the note, and false for a path with no note.
func (v *Vault) ReadContent(path string) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	content, isThere := v.notes[path]
	return content, isThere
}

// ListPaths returns the paths of the notes in order.
func (v *Vault) ListPaths() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Sorted(maps.Keys(v.notes))
}

// ListScans returns the paths of each scan.
func (v *Vault) ListScans() [][]string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.scans)
}

func (v *Vault) GetVault(ctx context.Context) (domain.Vault, error) {
	if err := v.check(ctx, "GetVault", ""); err != nil {
		return domain.Vault{}, err
	}
	return domain.Vault{ID: v.id}, nil
}

func (v *Vault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err := v.check(ctx, "Read", path); err != nil {
		return nil, domain.FileStat{}, err
	}
	content, isThere := v.ReadContent(path)
	if !isThere {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return []byte(content), domain.FileStat{Path: path}, nil
}

func (v *Vault) Write(ctx context.Context, path string, content []byte, _ domain.FileStat) (domain.FileStat, error) {
	if err := v.check(ctx, "Write", path); err != nil {
		return domain.FileStat{}, err
	}
	v.WriteFile(path, string(content))
	return domain.FileStat{Path: path}, nil
}

// Create stores the note, or returns ErrAlreadyExists for a path with a note.
func (v *Vault) Create(ctx context.Context, path string, content []byte) error {
	if err := v.check(ctx, "Create", path); err != nil {
		return err
	}
	if _, isThere := v.ReadContent(path); isThere {
		return host.ErrAlreadyExists
	}
	v.WriteFile(path, string(content))
	return nil
}

// Scan records the paths.
func (v *Vault) Scan(ctx context.Context, paths []string) error {
	if err := v.check(ctx, "Scan", ""); err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.scans = append(v.scans, slices.Clone(paths))
	return nil
}

func (v *Vault) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	if err := v.check(ctx, "ListPathsOfType", ""); err != nil {
		return nil, err
	}
	var paths []string
	for _, path := range v.ListPaths() {
		content, _ := v.ReadContent(path)
		if markdown.Parse(domain.FileStat{Path: path}, []byte(content)).Type == noteType {
			paths = append(paths, path)
		}
	}
	return paths, nil
}
