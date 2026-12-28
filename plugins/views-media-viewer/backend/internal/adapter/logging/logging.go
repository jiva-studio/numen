// Package logging writes the failures of the recorder to the log of the plugin.
package logging

import (
	"context"
	"log/slog"
)

// LogSaveFailure records why a recording was not saved.
func LogSaveFailure(ctx context.Context, err error) {
	slog.WarnContext(ctx, "recording not saved", "error", err)
}
