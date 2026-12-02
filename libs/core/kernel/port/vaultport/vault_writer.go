package vaultport

import (
	"context"
	"io"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

type NoteWriter interface {
	Write(ctx context.Context, path string, content []byte, stat domain.FileStat) (vault.WriteResult, error)
	Create(ctx context.Context, path string, content []byte) error
}

// FileWriter replaces whole files of a vault, notes or not, outside its service folder and its ignored files.
type FileWriter interface {
	// WriteFile replaces the file at path. A baseline that is not the zero stat must have the hash of the file on
	// disk, or nothing is written and edit.ErrStale is returned; a missing file is stale against such a baseline.
	WriteFile(ctx context.Context, path string, content []byte, baseline domain.FileStat) (vault.WriteResult, error)
}

type FolderWriter interface {
	MakeFolder(ctx context.Context, path string) error
	Import(ctx context.Context, path string, content io.Reader) error
	// Replace streams content over the file at path, whole or not at all. A baseline that is not the zero stat must have the
	// hash of the file at the rename, or the file is left as it is and edit.ErrStale is returned.
	Replace(ctx context.Context, path string, content io.Reader, baseline domain.FileStat) error
}

type FileMover interface {
	Move(ctx context.Context, from, to string) error
	// MoveFileWithHash moves a regular file when its hash matches, under the vault write lock.
	// When isAliasRequired is set, both spellings must resolve to that file.
	MoveFileWithHash(ctx context.Context, from, to, hash string, isAliasRequired bool) error
	// CheckMoveTarget returns vault.ErrAlreadyExists when a file other than the one at from is at to. On
	// a filesystem that ignores case or Unicode normalization, a path that differs from from only in
	// case or normalization is the same file.
	CheckMoveTarget(ctx context.Context, from, to string) error
	Remove(ctx context.Context, path string) error
	// RemoveUnchanged deletes the file at path only when its size and modification time are those of was, under the
	// write lock of the vault, and returns vault.ErrChanged and keeps the file when they are not.
	RemoveUnchanged(ctx context.Context, path string, was domain.FileStat) error
}

// TrashEmptier deletes what a vault keeps in its trash.
type TrashEmptier interface {
	// ClearTrash deletes everything under the vault's trash and returns the paths it could not delete.
	ClearTrash(ctx context.Context) (undeleted []string, err error)
}

// NoteWriters opens a vault for writing notes. Which vault a use case works on
// is decided while it runs.
type NoteWriters interface {
	OpenNoteWriter(v domain.Vault) (NoteWriter, error)
}

// FileWriters opens a vault for replacing its files.
type FileWriters interface {
	OpenFileWriter(v domain.Vault) (FileWriter, error)
}

// FolderWriters opens a vault for filling its folders.
type FolderWriters interface {
	OpenFolderWriter(v domain.Vault) (FolderWriter, error)
}

// VaultLocks holds a vault's write lock, so two writers do not change a vault at once.
type VaultLocks interface {
	// Lock waits while another holder has the lock and returns what releases it.
	Lock(ctx context.Context, v domain.Vault) (release func(), err error)
}
