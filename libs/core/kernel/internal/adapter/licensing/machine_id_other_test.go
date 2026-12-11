//go:build !darwin && !windows

package licensing

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMachineIDFileReader(t *testing.T) {
	t.Run("reads first non-empty file", func(t *testing.T) {
		dir := t.TempDir()
		emptyPath := filepath.Join(dir, "empty")
		validPath := filepath.Join(dir, "machine-id")
		if err := os.WriteFile(emptyPath, []byte("   \n"), 0o600); err != nil {
			t.Fatalf("write empty file: %v", err)
		}
		if err := os.WriteFile(validPath, []byte("  linux-machine-id-42 \n"), 0o600); err != nil {
			t.Fatalf("write valid file: %v", err)
		}

		reader := machineIDFileReader{
			paths: []string{filepath.Join(dir, "missing"), emptyPath, validPath},
		}
		got, err := reader.read(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "linux-machine-id-42" {
			t.Fatalf("got %q, want %q", got, "linux-machine-id-42")
		}
	})

	t.Run("returns empty when no file exists", func(t *testing.T) {
		reader := machineIDFileReader{
			paths: []string{filepath.Join(t.TempDir(), "missing")},
		}
		got, err := reader.read(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "" {
			t.Fatalf("got %q, want empty string", got)
		}
	})

	t.Run("propagates cancellation when context is canceled", func(t *testing.T) {
		dir := t.TempDir()
		validPath := filepath.Join(dir, "machine-id")
		if err := os.WriteFile(validPath, []byte("linux-machine-id-42\n"), 0o600); err != nil {
			t.Fatalf("write valid file: %v", err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		reader := machineIDFileReader{paths: []string{validPath}}
		got, err := reader.read(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got err %v, want %v", err, context.Canceled)
		}
		if got != "" {
			t.Fatalf("got %q, want empty string", got)
		}
	})
}
