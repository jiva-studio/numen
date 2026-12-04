package vaultwriter_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
)

// A hidden file is a copy a save left only when its target is a note or a file beside it.
func TestRemoveTempFilesKeepsAHiddenFileWithoutATarget(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{
		"Delta/photo.jpg":         "jpeg",
		"Delta/.photo.jpg.31415":  "half a jpeg",
		"Delta/.Nile.md.2718281":  "# Nile\n\nHalf of a sa",
		"Delta/.env.1":            "TOKEN=1",
		"Delta/.config.2024":      "colour = green",
		"Delta/.map.jpg.16180339": "a map whose picture is gone",
	})

	if err := (vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}).RemoveTempFiles(t.Context(), v); err != nil {
		t.Fatal(err)
	}

	for name, isKept := range map[string]bool{
		".photo.jpg.31415": false, ".Nile.md.2718281": false,
		".env.1": true, ".config.2024": true, ".map.jpg.16180339": true, "photo.jpg": true,
	} {
		_, err := os.Stat(filepath.Join(v.Path, "Delta", name))
		if hasFile := !errors.Is(err, fs.ErrNotExist); hasFile != isKept {
			t.Errorf("%s is kept %v, want %v (%v)", name, hasFile, isKept, err)
		}
	}
}
