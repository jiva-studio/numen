package vector

import (
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultdata"
)

const (
	// DataID is the id of the vectors among the data of a vault that the application declares.
	DataID      = "embeddings"
	FilesFolder = "embeddings"
	// FileSizeLimit is the size past which a file of vectors is closed.
	FileSizeLimit = 256 << 10
	FileVersion   = 1
	// HashSize is the length of the hash a vector is kept under.
	HashSize = 32
)

// ErrNewerFile is a file of vectors in a format of a newer version.
var ErrNewerFile = errors.New("the file of vectors is of a newer version")

// ErrDamagedFile is a file of vectors that cannot be read or holds what such a file must not.
var ErrDamagedFile = errors.New("the file of vectors is damaged")

// Recipe is what a set of vectors was made by: the key they are kept under, the name of the model and their width.
type Recipe struct {
	Key   string
	Name  string
	Width int
}

// SharedVector is a vector with the hash of the text it was made from.
type SharedVector struct {
	Hash  []byte
	Value []byte
}

// File is what a file of vectors holds: the vectors of one recipe.
type File struct {
	Recipe  Recipe
	Vectors []SharedVector
}

// FileState is what a device knows of a file of vectors of a vault. IsOwn is set on a file this device wrote, and
// IsCurrent on the one it adds the vectors of its recipe to.
type FileState struct {
	Name      string
	Recipe    string
	Size      int64
	ModTime   time.Time
	IsOwn     bool
	IsCurrent bool
}

// IsFileName reports whether name is a file of vectors, relative to the service folder.
func IsFileName(name string) bool {
	return vaultdata.Entry{Mask: FilesFolder + "/*.db"}.IsNaming(name)
}
