package app

import (
	"io"
	"log/slog"
	"os"
)

func getWailsLogger() *slog.Logger {
	// Without a logger, a build with the production tag discards the log of Wails,
	// and a build without it writes the log to stderr in Wails' own format.
	if !isProductionBuild {
		return nil
	}
	return newWailsLogger(os.Stderr)
}

func newWailsLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelWarn}))
}
