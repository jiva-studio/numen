// Package logging writes the failures of the plugin to the default log of the process.
package logging

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// Warn writes message and the error at the warning level.
func Warn(message string, err error) {
	slog.Warn(message, "error", err)
}

// ReportPassFailure writes a failed sync pass over a vault: at the warning level when the next pass is expected to succeed
// (the server was unreachable or the transfer timed out), at the error level otherwise.
func ReportPassFailure(ctx context.Context, vault domain.VaultID, err error) {
	level := slog.LevelError
	if isTransient(err) {
		level = slog.LevelWarn
	}
	slog.Log(ctx, level, "a pass over a vault failed", "operation", "sync pass", "vault", vault, "error", err)
}

func isTransient(err error) bool {
	return errors.Is(err, session.ErrUnreachable) || errors.Is(err, transfer.ErrTransferStalled) || errors.Is(err, context.DeadlineExceeded)
}
