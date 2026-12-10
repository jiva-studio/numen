// Package logging writes the failures of the plugin to the default log of the process.
package logging

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// Warn writes message and the error at the warning level.
func Warn(message string, err error) {
	slog.Warn(message, "error", err)
}

// ReportLoopEnd writes a loop of the sync that ended while it was to run, at the warning level.
func ReportLoopEnd(name string, err error) {
	slog.Warn("a loop of Numen Sync ended", "loop", name, "error", err)
}

// ReportPassFailure writes a failed sync pass over a vault: at the warning level when the next pass is expected to succeed
// (the server was unreachable or the transfer timed out), at the error level otherwise. The id the server gave to the
// refused call goes with it, so the line matches the one of the server.
func ReportPassFailure(ctx context.Context, vault domain.VaultID, err error) {
	level := slog.LevelError
	if isTransient(err) {
		level = slog.LevelWarn
	}
	slog.Log(ctx, level, "a pass over a vault failed", append([]any{"operation", "sync pass", "vault", vault, "error", err}, getRequestID(err)...)...)
}

// ReportSignInFailure writes a failed sign-in at the warning level, with the id the server gave to the refused call.
func ReportSignInFailure(ctx context.Context, err error) {
	slog.Log(ctx, slog.LevelWarn, "a sign-in failed", append([]any{"operation", "sign in", "error", err}, getRequestID(err)...)...)
}

func getRequestID(err error) []any {
	if id := syncprotocol.GetRequestID(err); id != "" {
		return []any{"request_id", id}
	}
	return nil
}

func isTransient(err error) bool {
	return errors.Is(err, session.ErrUnreachable) || errors.Is(err, transfer.ErrTransferStalled) || errors.Is(err, context.DeadlineExceeded)
}
