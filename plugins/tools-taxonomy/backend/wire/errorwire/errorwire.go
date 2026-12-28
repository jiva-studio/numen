// Package errorwire turns the errors of the methods into the codes and the keys of the sentences the
// frontend reads, and writes the full errors to the log.
package errorwire

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
)

// ConvertError returns the failure of a method as the frontend reads it.
func ConvertError(ctx context.Context, err error) error {
	logFailure(ctx, err)
	switch {
	case errors.Is(err, host.ErrNoVault):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.noVault")
	case errors.Is(err, host.ErrReadOnly):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.readOnly")
	case errors.Is(err, host.ErrPermissionDenied):
		return server.NewAPIError(server.CodePermissionDenied, "error.internal")
	}
	return server.NewAPIError(server.CodeInternal, "error.internal")
}

// ConvertNoteError returns the key of the sentence that says why the note at path was not written.
func ConvertNoteError(ctx context.Context, path string, err error) string {
	logFailure(ctx, fmt.Errorf("set the tags of %s: %w", path, err))
	switch {
	case errors.Is(err, host.ErrStale):
		return "error.noteChanged"
	case errors.Is(err, host.ErrNotExist):
		return "error.noNote"
	case errors.Is(err, host.ErrLockedByAnother):
		return "error.fileLocked"
	case errors.Is(err, host.ErrReadOnly):
		return "error.readOnly"
	}
	return "error.internal"
}

func logFailure(ctx context.Context, err error) {
	if ctx.Err() == nil {
		slog.WarnContext(ctx, "a method of the tags failed", "error", err)
	}
}
