package transfer

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Body is the writing of a file into the vault at the path over the baseline, made ready before the record is moved to
// the new base. A nil baseline writes a file that is not there yet.
type Body func(ctx context.Context, filePath string, baseline *domain.FileStat) error

// LocalFile is what the vault holds at a path: the hash of the file, empty when there is none, its stat, and whether it
// is kept listed without its content.
type LocalFile struct {
	Path     string
	Hash     string
	Stat     domain.FileStat
	IsListed bool
}

// GetBaseline returns the stat a change of the file is checked against: none for a listed file.
func GetBaseline(stat domain.FileStat, isListed bool) *domain.FileStat {
	if isListed {
		return nil
	}
	return &stat
}

// WriteError is a refusal of the host to write one file. It stops that file only.
type WriteError struct {
	path  string
	cause error
}

// NewWriteError returns the refusal of the host to write the file.
func NewWriteError(path string, cause error) *WriteError {
	return &WriteError{path: path, cause: cause}
}

// Error names the file and the cause.
func (e *WriteError) Error() string { return fmt.Sprintf("write %s: %v", e.path, e.cause) }

// Unwrap returns the cause.
func (e *WriteError) Unwrap() error { return e.cause }

// GetPath returns the path of the file the host refused.
func (e *WriteError) GetPath() string { return e.path }

// GetWriteError returns the refusal in the error, unless the context of the write ended.
func GetWriteError(ctx context.Context, err error) (*WriteError, bool) {
	var refusal *WriteError
	return refusal, errors.As(err, &refusal) && ctx.Err() == nil
}
