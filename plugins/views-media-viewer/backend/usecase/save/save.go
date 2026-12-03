// Package save stores a captured audio recording in a vault.
package save

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-media-viewer/backend/domain/recording"
)

// Files is the files of one vault a recording is stored in.
type Files interface {
	Read(ctx context.Context, path string) ([]byte, domain.FileStat, error)
	Create(ctx context.Context, path string, content []byte) error
}

// InvalidError is the failure of a recording that cannot be stored as it is: it names no vault, has no audio, or
// its folder, media type or start cannot make a path.
type InvalidError struct {
	Err error
}

// Error returns the reason.
func (e InvalidError) Error() string { return e.Err.Error() }

// Unwrap returns the reason.
func (e InvalidError) Unwrap() error { return e.Err }

var errIncomplete = errors.New("A recording needs a vault and captured audio")

// Recording is the audio captured in a vault, with where and when it was captured.
type Recording struct {
	VaultID   string
	Folder    string
	MediaType string
	StartedAt string
	Content   []byte
}

// UseCase stores recordings in the vaults open returns.
type UseCase struct {
	open func(id domain.VaultID) Files
}

// New returns the use case over the files of the vaults open returns.
func New(open func(id domain.VaultID) Files) UseCase {
	return UseCase{open: open}
}

// Execute stores the recording at the path its folder, media type and start make, and returns the path. Saving a
// recording again with the same bytes succeeds and returns the same path, so a retry after a lost answer is safe;
// another file at that path is an error.
func (u UseCase) Execute(ctx context.Context, rec Recording) (string, error) {
	if len(rec.Content) == 0 || rec.VaultID == "" {
		return "", InvalidError{Err: errIncomplete}
	}
	name, err := recording.GetPath(rec.Folder, rec.MediaType, rec.StartedAt)
	if err != nil {
		return "", InvalidError{Err: err}
	}
	files := u.open(domain.VaultID(rec.VaultID))
	err = files.Create(ctx, name, rec.Content)
	if errors.Is(err, host.ErrAlreadyExists) {
		data, _, readErr := files.Read(ctx, name)
		if readErr == nil && bytes.Equal(data, rec.Content) {
			return name, nil
		}
	}
	if err != nil {
		return "", fmt.Errorf("save recording: %w", err)
	}
	return name, nil
}
