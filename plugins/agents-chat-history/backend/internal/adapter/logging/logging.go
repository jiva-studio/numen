// Package logging writes the failures of the background work of the archive to the default log of the process.
package logging

import "log/slog"

// WriteFailure writes the message and the error at the warning level.
func WriteFailure(message string, err error) {
	slog.Warn(message, "error", err)
}
