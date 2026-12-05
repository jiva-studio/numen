// Package logging writes the warnings of the ACP sessions to the default log of the process.
package logging

import "log/slog"

// Log is the default slog logger of the process at the time of each message.
type Log struct{}

// Warn writes message and its key-value pairs at the warning level.
func (Log) Warn(message string, args ...any) {
	slog.Warn(message, args...)
}
