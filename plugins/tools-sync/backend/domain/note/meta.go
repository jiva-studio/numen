package note

import (
	"errors"
	"fmt"
	"io"
)

// ErrCannotOpenMeta means the metadata of a revision does not open with the vault key.
var ErrCannotOpenMeta = errors.New("the metadata of the revision cannot be opened")

// KindMarkdown is the Kind a note that is read as text has; any other file is binary.
const KindMarkdown = "markdown"

// Meta is what a revision says of its note, sealed with the vault key.
type Meta struct {
	Path  string
	Size  int64
	MTime int64
	Hash  string
	Key   []byte
	Kind  string
}

func NewID(random io.Reader, n int) ([]byte, error) {
	id := make([]byte, n)
	if _, err := io.ReadFull(random, id); err != nil {
		return nil, fmt.Errorf("read random bytes: %w", err)
	}
	return id, nil
}
