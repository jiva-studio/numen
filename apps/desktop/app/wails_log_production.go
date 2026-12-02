//go:build production

package app

import (
	"log/slog"
	"os"
)

// A release build of Wails discards its own log when no logger is given.
func getWailsLogger() *slog.Logger {
	return newWailsLogger(os.Stderr)
}
