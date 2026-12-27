// Package testsupport holds the stubs of the host the tests of the plugin are built with. Like every call to the
// host, a call with a canceled context returns the error of the context.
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

// Vault keeps the text of the notes by path. The type, the title and the identity of a note are read from its text.
type Vault struct {
	mu    sync.Mutex
	notes map[string]string
	errs  map[string]error
	scans [][]string
}

func NewVault() *Vault {
	return &Vault{mu: sync.Mutex{}, notes: map[string]string{}, errs: map[string]error{}, scans: nil}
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

// SetReadError makes every read of the note return err.
func (v *Vault) SetReadError(path string, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.errs[path] = err
}

// ReadContent returns the text of the note, and false for a path with no note.
func (v *Vault) ReadContent(path string) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	content, isThere := v.notes[path]
	return content, isThere
}

// ListScans returns the paths of each scan, in order.
func (v *Vault) ListScans() [][]string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.scans)
}

func (v *Vault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err := ctx.Err(); err != nil {
		return nil, domain.FileStat{}, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.errs[path]; err != nil {
		return nil, domain.FileStat{}, err
	}
	content, isThere := v.notes[path]
	if !isThere {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return []byte(content), domain.FileStat{Path: path}, nil
}

func (v *Vault) Write(ctx context.Context, path string, content []byte, _ domain.FileStat) (domain.FileStat, error) {
	if err := ctx.Err(); err != nil {
		return domain.FileStat{}, err
	}
	v.WriteFile(path, string(content))
	return domain.FileStat{Path: path}, nil
}

// Create stores the note, or returns ErrAlreadyExists for a path with a note.
func (v *Vault) Create(ctx context.Context, path string, content []byte) error {
	if err := ctx.Err(); err != nil {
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
	if err := ctx.Err(); err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.scans = append(v.scans, slices.Clone(paths))
	return nil
}

func (v *Vault) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	var paths []string
	for _, path := range slices.Sorted(maps.Keys(v.notes)) {
		if v.parse(path).Type == noteType {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

func (v *Vault) GetNotes(ctx context.Context, paths []string) (map[string]domain.NoteRef, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	refs := map[string]domain.NoteRef{}
	for _, path := range paths {
		if _, isThere := v.notes[path]; isThere {
			note := v.parse(path)
			refs[path] = domain.NoteRef{Path: path, Title: note.Title, ID: note.ID}
		}
	}
	return refs, nil
}

func (v *Vault) parse(path string) domain.Note {
	return markdown.Parse(domain.FileStat{Path: path}, []byte(v.notes[path]))
}
