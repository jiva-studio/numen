package indexing

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ErrNoteUnreadable is the error of a note read again whose file could not be read.
var ErrNoteUnreadable = errors.New("the note could not be read")

// ReadNoteAgain fails on a note whose file cannot be read, where a pass over the vault skips it.
type ReadNoteAgain struct {
	refresh Refresher
}

// NewReadNoteAgain returns the use case over refresh, which reads the notes at paths and reports the paths
// it could not read.
func NewReadNoteAgain(refresh Refresher) *ReadNoteAgain {
	return &ReadNoteAgain{refresh: refresh}
}

// Execute returns an error that wraps ErrNoteUnreadable when the file at path could not be read.
func (u *ReadNoteAgain) Execute(ctx context.Context, v domain.Vault, path string) error {
	result, err := u.refresh.Execute(ctx, v, []string{path})
	if err != nil {
		return err
	}
	if slices.Contains(result.Unreadable, path) {
		return fmt.Errorf("%s: %w", path, ErrNoteUnreadable)
	}
	return nil
}
