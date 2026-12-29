package derivedfile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// DataFiles reads and writes the files of the store of a vault that are a part of the vault. A name is relative to
// the service folder and begins with a folder, the area the store of the call is opened on.
type DataFiles struct {
	Options vaultconfig.Options
}

func (f DataFiles) open(v domain.Vault, name string) (*DerivedStore, error) {
	area, _, isInArea := strings.Cut(name, "/")
	if !isInArea {
		return nil, fmt.Errorf("%q is in no folder of the store: %w", name, vault.ErrOutside)
	}
	return OpenDerived(v.Path, f.Options, area)
}

// Stat returns the size and the modification time of the file. A missing file returns fs.ErrNotExist, and a folder
// edit.ErrIsFolder.
func (f DataFiles) Stat(_ context.Context, v domain.Vault, name string) (domain.FileStat, error) {
	store, err := f.open(v, name)
	if err != nil {
		return domain.FileStat{}, err
	}
	info, err := statName(store, name)
	if err != nil {
		return domain.FileStat{}, err
	}
	if info.IsDir() {
		return domain.FileStat{}, fmt.Errorf("%s: %w", name, edit.ErrIsFolder)
	}
	if !info.Mode().IsRegular() {
		return domain.FileStat{}, fmt.Errorf("%s is not a file: %w", name, vault.ErrOutside)
	}
	return domain.FileStat{Path: name, Size: info.Size(), ModTime: info.ModTime()}, nil
}

// Open opens the file for reading.
func (f DataFiles) Open(ctx context.Context, v domain.Vault, name string) (io.ReadSeekCloser, error) {
	store, err := f.open(v, name)
	if err != nil {
		return nil, err
	}
	file, _, err := store.Open(ctx, name)
	return file, err
}

// List returns the regular files directly in the folder of the service folder, sorted by name.
func (f DataFiles) List(ctx context.Context, v domain.Vault, folder string) ([]domain.FileStat, error) {
	store, err := f.open(v, folder+"/")
	if err != nil {
		return nil, err
	}
	found, err := store.List(ctx, folder)
	if err != nil {
		return nil, err
	}
	out := make([]domain.FileStat, 0, len(found))
	for _, one := range found {
		stat, err := f.Stat(ctx, v, one.Name)
		// A file removed since the listing, and one that leads out of the folder, is left out.
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, vault.ErrOutside) || errors.Is(err, edit.ErrIsFolder) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, stat)
	}
	return out, nil
}

// Write replaces the file whole, by a rename.
func (f DataFiles) Write(ctx context.Context, v domain.Vault, name string, from io.Reader) error {
	store, err := f.open(v, name)
	if err != nil {
		return err
	}
	_, err = store.WriteStream(ctx, name, from)
	return err
}

func (f DataFiles) Remove(ctx context.Context, v domain.Vault, name string) error {
	store, err := f.open(v, name)
	if err != nil {
		return err
	}
	return store.Remove(ctx, name)
}

// Claim holds the folder of the service folder for the writer of its files until the returned function is called,
// and fails with vault.ErrClaimed while another caller holds it, in this process or another.
func (f DataFiles) Claim(ctx context.Context, v domain.Vault, folder string) (func() error, error) {
	store, err := f.open(v, folder+"/")
	if err != nil {
		return nil, err
	}
	return store.ClaimName(ctx, folder+"/write")
}
