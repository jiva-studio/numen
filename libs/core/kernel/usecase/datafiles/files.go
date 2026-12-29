package datafiles

import (
	"context"
	"io"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// DataReader reads the files of the service folder of a vault that are a part of the vault. A name is relative to
// that folder.
type DataReader interface {
	Stat(ctx context.Context, v domain.Vault, name string) (domain.FileStat, error)
	Open(ctx context.Context, v domain.Vault, name string) (io.ReadSeekCloser, error)
	// List returns the files directly in the folder, and none for a folder that is missing.
	List(ctx context.Context, v domain.Vault, folder string) ([]domain.FileStat, error)
}

// DataWriter writes and removes those files. A write replaces the file whole.
type DataWriter interface {
	Write(ctx context.Context, v domain.Vault, name string, from io.Reader) error
	Remove(ctx context.Context, v domain.Vault, name string) error
}
