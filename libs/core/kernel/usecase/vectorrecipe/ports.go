package vectorrecipe

import (
	"context"
	"io"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Files are the files of vectors in the service folder of a vault. A name is relative to that folder.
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

// FileFormat reads and writes a file of vectors.
type FileFormat interface {
	// DecodeFile returns vector.ErrNewerFile or vector.ErrDamagedFile for a file it does not read.
	DecodeFile(ctx context.Context, data []byte) (vector.File, error)
	// AppendToFile returns the file data with the vectors of add in it. An empty data is a new file.
	AppendToFile(ctx context.Context, data []byte, add vector.File) ([]byte, error)
}

// FileStates is what this device knows of the files of vectors of a vault.
type FileStates interface {
	ListFiles(ctx context.Context, vaultID domain.VaultID) ([]vector.FileState, error)
	// SaveFile keeps the state and the hashes the file holds, in place of what was kept of it.
	SaveFile(ctx context.Context, vaultID domain.VaultID, file vector.FileState, hashes [][]byte) error
	// ForgetFile drops the state and leaves the vectors of the file.
	ForgetFile(ctx context.Context, vaultID domain.VaultID, name string) error
}

// UnwrittenVectors are the vectors the index holds for the texts of a vault that are in none of its files.
type UnwrittenVectors interface {
	ListUnwritten(ctx context.Context, vaultID domain.VaultID, recipe vector.Recipe, limit int) ([]vector.SharedVector, error)
}

// VectorImporter brings the vectors of a file into the index.
type VectorImporter interface {
	// ImportVectors returns how many the index did not hold, and vector.ErrDamagedFile for a recipe it holds at
	// another width.
	ImportVectors(ctx context.Context, recipe vector.Recipe, vectors []vector.SharedVector) (int, error)
}

// UsedVectors reports which vectors of a file a text of the vault still has.
type UsedVectors interface {
	// ListUsedHashes returns those hashes, and how many hashes the file holds.
	ListUsedHashes(ctx context.Context, vaultID domain.VaultID, name string) ([][]byte, int, error)
}

// CurrentRecipe returns the recipe search uses now, and false where there is none.
type CurrentRecipe func() (vector.Recipe, bool)

// VaultReport receives a vault whose files of vectors, or whose vectors, changed.
type VaultReport func(vaultID domain.VaultID)
