//go:build !production

package app

import "log/slog"

// Without a logger, a build without the production tag logs through Wails' own logger to the process error stream.
func getWailsLogger() *slog.Logger {
	return nil
}
