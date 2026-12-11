package file

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// FileWriters opens a vault for replacing its files.
type FileWriters interface {
	OpenFileWriter(v domain.Vault) (vaultport.FileWriter, error)
}

// WriteFile replaces a file of a vault, a note or any other file, and updates the index for it.
type WriteFile struct {
	writers   FileWriters
	index     edit.IndexUpdater
	admission vaultport.WriteAdmission
}

func NewWriteFile(writers FileWriters, index edit.IndexUpdater) WriteFile {
	return WriteFile{writers: writers, index: index}
}

// WithAdmission returns the use case that writes only what admission admits.
func (u WriteFile) WithAdmission(admission vaultport.WriteAdmission) WriteFile {
	u.admission = admission
	return u
}

// WriteResult is the file stat a write left, with its hash and the version of the vault. IndexOutdated is true
// when the file was written and the index did not follow.
type WriteResult struct {
	domain.FileStat
	IndexOutdated bool
}

// Execute replaces the file if it still matches the baseline and returns the new file stat, with its
// hash and the version of the vault. A file that was written and not indexed is written: the result says so
// in IndexOutdated, and the error is edit.ErrIndexOutdated, which the plugins see.
func (u WriteFile) Execute(
	ctx context.Context, v domain.Vault, path string, content []byte, baseline domain.FileStat,
) (WriteResult, error) {
	if err := vaultdomain.CheckWrite(ctx, v); err != nil {
		return WriteResult{}, err
	}
	release, err := u.admission.Begin()
	if err != nil {
		return WriteResult{}, err
	}
	defer release()
	writer, err := u.writers.OpenFileWriter(v)
	if err != nil {
		return WriteResult{}, err
	}
	written, err := writer.WriteFile(ctx, path, content, baseline)
	if err != nil {
		return WriteResult{}, err
	}
	stat := written.Stat
	stat.Version = written.Version
	if err := edit.WrapIndexOutdated(u.index(ctx, v, []string{path}), path); err != nil {
		return WriteResult{FileStat: stat, IndexOutdated: true}, err
	}
	return WriteResult{FileStat: stat}, nil
}

// FileCreator creates a new vault file with the supplied bytes.
type FileCreator interface {
	CreateFile(ctx context.Context, v domain.Vault, path string, content []byte) error
}

// CreateFile makes a file of a vault that is not there and updates the index for it.
type CreateFile struct {
	writers FileCreator
	index   edit.IndexUpdater
}

func NewCreateFile(writers FileCreator, index edit.IndexUpdater) CreateFile {
	return CreateFile{writers: writers, index: index}
}

// Execute writes the file, or returns vault.ErrAlreadyExists when the path holds one. A file that was
// written and not indexed returns edit.ErrIndexOutdated.
func (u CreateFile) Execute(ctx context.Context, v domain.Vault, path string, content []byte) error {
	if err := vaultdomain.CheckWrite(ctx, v); err != nil {
		return err
	}
	if err := u.writers.CreateFile(ctx, v, path, content); err != nil {
		return err
	}
	return edit.WrapIndexOutdated(u.index(ctx, v, []string{path}), path)
}

// ScanFiles updates the index for files of a vault that were written outside the core.
type ScanFiles struct {
	index edit.IndexUpdater
}

func NewScanFiles(index edit.IndexUpdater) ScanFiles {
	return ScanFiles{index: index}
}

// Execute indexes the files at the paths. A failed index update returns edit.ErrIndexOutdated.
func (u ScanFiles) Execute(ctx context.Context, v domain.Vault, paths []string) error {
	return edit.WrapIndexOutdated(u.index(ctx, v, paths), paths...)
}
