// Package testsupport holds the stubs of the host the tests of the plugin are built with. Like every call to the
// host, a call with a canceled context returns the error of the context.
package testsupport

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
)

// Vault keeps the text of the notes of one vault by path. Scanned lists the paths of each scan.
type Vault struct {
	Notes   map[string]string
	Scanned [][]string
}

func NewVault(notes map[string]string) *Vault {
	return &Vault{Notes: maps.Clone(notes), Scanned: nil}
}

func (v *Vault) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	_, stat, err := v.Read(ctx, path)
	return stat, err
}

func (v *Vault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err := ctx.Err(); err != nil {
		return nil, domain.FileStat{}, err
	}
	content, isThere := v.Notes[path]
	if !isThere {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return []byte(content), domain.FileStat{Path: path, Hash: domain.HashContent([]byte(content))}, nil
}

// ReadRange returns ErrNotText: the vault has notes, which are read whole.
func (v *Vault) ReadRange(ctx context.Context, _ string, _, _ int) (host.FileRange, error) {
	if err := ctx.Err(); err != nil {
		return host.FileRange{}, err
	}
	return host.FileRange{}, host.ErrNotText
}

// Write returns ErrStale when the baseline is not the hash of the note.
func (v *Vault) Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	stat, err := v.StatFile(ctx, path)
	if err != nil {
		return domain.FileStat{}, err
	}
	if stat.Hash != baseline.Hash {
		return domain.FileStat{}, host.ErrStale
	}
	v.Notes[path] = string(content)
	return v.StatFile(ctx, path)
}

func (v *Vault) Create(ctx context.Context, path string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, isThere := v.Notes[path]; isThere {
		return host.ErrAlreadyExists
	}
	v.Notes[path] = string(content)
	return nil
}

func (v *Vault) Scan(ctx context.Context, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	v.Scanned = append(v.Scanned, slices.Clone(paths))
	return nil
}

func (v *Vault) GetNotes(ctx context.Context, paths []string) (map[string]domain.NoteRef, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	refs := map[string]domain.NoteRef{}
	for _, path := range paths {
		if content, isThere := v.Notes[path]; isThere {
			note := markdown.Parse(domain.FileStat{Path: path}, []byte(content))
			refs[path] = domain.NoteRef{Path: path, Title: note.Title, ID: note.ID}
		}
	}
	return refs, nil
}

func (v *Vault) ListNamedPaths(ctx context.Context, name string) ([]string, error) {
	paths, err := v.ListPathsOfType(ctx, domain.TypeNote)
	return slices.DeleteFunc(paths, func(path string) bool { return domain.GetBasename(path) != name }), err
}

// ListPathsOfType returns every file that ends in .md, for any type.
func (v *Vault) ListPathsOfType(ctx context.Context, _ domain.NoteType) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	paths := slices.Sorted(maps.Keys(v.Notes))
	return slices.DeleteFunc(paths, func(path string) bool { return !strings.HasSuffix(path, ".md") }), nil
}
