package vaultwriter_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// A hidden file is a copy a save left only when its target is a note or a file beside it.
func TestRemoveTempFilesKeepsAHiddenFileWithoutATarget(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{
		"Delta/photo.jpg":         "jpeg",
		"Delta/.photo.jpg.31415":  "half a jpeg",
		"Delta/.Nile.md.2718281":  "# Nile\n\nHalf of a sa",
		"Delta/.env.1":            "TOKEN=1",
		"Delta/.config.2024":      "color = green",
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

func TestRemoveTempFilesSkipsIgnoredAndServiceFolders(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"notes/.draft.md.11":        "partial note",
		"notes/.photos.12":          "folder target",
		"notes/photos/image.jpg":    "image",
		"notes/.draft.md.tmp":       "ordinary file",
		"ignored/.draft.md.13":      "ignored copy",
		"notes/.numen/.draft.md.14": "service copy",
	}
	root := vaulttest.CreateVault(t, files, []string{"ignored/"})
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	if err := writers.RemoveTempFiles(t.Context(), domain.Vault{Path: root}); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if name == "notes/.draft.md.11" {
			if !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("temporary note read returned %q, %v", body, err)
			}
			continue
		}
		if err != nil || string(body) != content {
			t.Errorf("%s = %q, %v, want %q", name, body, err, content)
		}
	}
}

func TestRemoveTempFilesReturnsCancellationAndMissingRootErrors(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{".draft.md.12": "partial"})
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := writers.RemoveTempFiles(ctx, v); !errors.Is(err, context.Canceled) {
		t.Errorf("RemoveTempFiles returned %v, want cancellation", err)
	}
	if got := readFile(t, filepath.Join(v.Path, ".draft.md.12")); got != "partial" {
		t.Errorf("copy after cancellation = %q", got)
	}
	v.Path = filepath.Join(v.Path, "absent")
	if err := writers.RemoveTempFiles(t.Context(), v); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("RemoveTempFiles returned %v, want a missing root error", err)
	}
}
