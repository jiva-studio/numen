// Package local is the files of a vault on this device as a pull reads and writes them.
package local

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/layer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Files is the files of one vault and the files it lists without their content.
type Files struct {
	files       ports.Files
	absent      ports.Absent
	moves       ports.Transfers
	listed      map[string]string
	isLazyHeavy bool
}

// Source is where the files of the vaults are read and written. With IsLazyHeavy a heavy file is listed instead of
// downloaded. Data is the declared files of the service folder.
type Source struct {
	Vaults      ports.Host
	IsLazyHeavy bool
	Data        ports.Data
}

// New returns the files of the vault.
func New(source Source, vault domain.VaultID) *Files {
	vaults := source.Vaults
	return &Files{
		files: vaults.GetFiles(vault), absent: vaults.GetAbsent(vault), moves: vaults.GetTransfers(vault), listed: nil, isLazyHeavy: source.IsLazyHeavy,
	}
}

// Read returns an empty hash when there is no file, and the listed hash with isListed and no stat for a file kept
// without its content.
func (f *Files) Read(ctx context.Context, path string) (transfer.LocalFile, error) {
	stat, err := f.files.StatFile(ctx, path)
	if errors.Is(err, host.ErrNotExist) {
		return transfer.LocalFile{Path: path, Hash: "", Stat: domain.FileStat{}, IsListed: false}, nil
	}
	if errors.Is(err, host.ErrFileAbsent) {
		hash, err := f.getListedHash(ctx, path)
		return transfer.LocalFile{Path: path, Hash: hash, Stat: domain.FileStat{}, IsListed: err == nil}, err
	}
	if err != nil {
		return transfer.LocalFile{Path: path, Hash: "", Stat: domain.FileStat{}, IsListed: false}, err
	}
	return transfer.LocalFile{Path: path, Hash: stat.Hash, Stat: stat, IsListed: false}, nil
}

func (f *Files) getListedHash(ctx context.Context, filePath string) (string, error) {
	if f.listed == nil {
		files, err := f.absent.ListAbsentFiles(ctx)
		if err != nil {
			return "", err
		}
		if err := note.CheckRoom(len(files) - 1); err != nil {
			return "", err
		}
		f.listed = make(map[string]string, len(files))
		for _, file := range files {
			f.listed[file.Path] = file.Hash
		}
	}
	hash, isListed := f.listed[filePath]
	if !isListed {
		return "", fmt.Errorf("read %s: %w", filePath, host.ErrFileAbsent)
	}
	return hash, nil
}

// IsLazy reports whether the file is listed instead of downloaded.
func (f *Files) IsLazy(meta note.Meta, isListed bool) bool {
	if isListed {
		return true
	}
	if !f.isLazyHeavy {
		return false
	}
	return layer.ClassifyLayer(meta.Path, meta.Size) == layer.OnTap
}

// Stat returns the stat of the file.
func (f *Files) Stat(ctx context.Context, path string) (domain.FileStat, error) {
	return f.files.StatFile(ctx, path)
}

// Write writes a small file over the baseline. A nil baseline creates a file that is not there yet.
func (f *Files) Write(ctx context.Context, path string, plain []byte, baseline *domain.FileStat) error {
	if baseline == nil {
		return f.files.Create(ctx, path, plain)
	}
	_, err := f.files.Write(ctx, path, plain, *baseline)
	return err
}

// Place puts a staged download at the path over the baseline.
func (f *Files) Place(ctx context.Context, name, path, hash string, baseline *domain.FileStat) error {
	_, err := f.moves.PlaceFile(ctx, name, path, hash, baseline)
	return err
}

// Move moves the file or folder over the baseline. The listed files are read again after it: a folder moves all
// it lists.
func (f *Files) Move(ctx context.Context, from, to string, baseline *domain.FileStat) error {
	_, err := f.moves.MoveFile(ctx, from, to, baseline)
	f.listed = nil
	return err
}

// Remove removes the file unless it changed since the baseline; a nil baseline removes it as it is.
func (f *Files) Remove(ctx context.Context, path string, baseline *domain.FileStat) error {
	_, err := f.moves.RemoveFile(ctx, path, baseline)
	return err
}

// Evict drops the content of the file with the hash and keeps it listed.
func (f *Files) Evict(ctx context.Context, path, hash string) error {
	if err := f.absent.EvictFile(ctx, path, hash); err != nil {
		return err
	}
	if f.listed != nil {
		f.listed[path] = hash
	}
	return nil
}

// List lists the file without its content.
func (f *Files) List(ctx context.Context, meta note.Meta) error {
	entry := host.AbsentFile{Path: meta.Path, Size: meta.Size, ModTime: time.Unix(0, meta.MTime), Hash: meta.Hash}
	if err := f.absent.PutAbsentFiles(ctx, []host.AbsentFile{entry}); err != nil {
		return err
	}
	if f.listed != nil {
		f.listed[meta.Path] = meta.Hash
	}
	return nil
}

// DropListed removes the entry of a file kept without its content, and does nothing when the path holds none.
func (f *Files) DropListed(ctx context.Context, filePath string) error {
	if _, err := f.getListedHash(ctx, filePath); errors.Is(err, host.ErrFileAbsent) {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := f.moves.RemoveFile(ctx, filePath, nil); err != nil && !errors.Is(err, host.ErrNotExist) {
		return err
	}
	delete(f.listed, filePath)
	return nil
}
