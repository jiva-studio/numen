package history

import (
	"context"
	"io"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

// Files are the files of the history in the service folder of a vault. A name is relative to that folder.
type Files interface {
	// List returns the files directly in the folder, and none for a folder that is missing. It returns
	// fs.ErrNotExist for a vault that is not there.
	List(ctx context.Context, v domain.Vault, folder string) ([]domain.FileStat, error)
	Open(ctx context.Context, v domain.Vault, name string) (io.ReadSeekCloser, error)
	// Write replaces the file whole.
	Write(ctx context.Context, v domain.Vault, name string, from io.Reader) error
	Remove(ctx context.Context, v domain.Vault, name string) error
}

// Claims holds the files of a vault for one writer among the processes that open the vault.
type Claims interface {
	// Claim returns vault.ErrClaimed while another process holds the folder.
	Claim(ctx context.Context, v domain.Vault, folder string) (func() error, error)
}

// FileFormat reads and writes a file of the history.
type FileFormat interface {
	// DecodeFile returns historydomain.ErrNewerFile or historydomain.ErrDamagedFile for a file it does not read.
	DecodeFile(ctx context.Context, data []byte, maxContentSize int64) (historydomain.File, error)
	// AppendToFile returns the file data with add in it. An empty data is a new file.
	AppendToFile(ctx context.Context, data []byte, add historydomain.File) ([]byte, error)
}

// FileStates is what this device knows of the files of the history of a vault.
type FileStates interface {
	ListFiles(ctx context.Context, vaultID domain.VaultID) ([]historydomain.FileState, error)
	// SaveFile keeps the state. A current file closes the one that was current before it.
	SaveFile(ctx context.Context, vaultID domain.VaultID, file historydomain.FileState) error
	// ForgetFile drops the state and leaves the entries of the file.
	ForgetFile(ctx context.Context, vaultID domain.VaultID, name string) error
}

// FileEntries are the entries of the history by the file they are in.
type FileEntries interface {
	// RemoveFileEntries drops the entries of the file and its state.
	RemoveFileEntries(ctx context.Context, vaultID domain.VaultID, name string) error
}
