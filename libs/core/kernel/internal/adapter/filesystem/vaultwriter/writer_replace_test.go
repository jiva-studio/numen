package vaultwriter_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

type editWhileReading struct {
	source io.Reader
	edit   func()
	isDone bool
}

func (e *editWhileReading) Read(p []byte) (int, error) {
	if !e.isDone {
		e.isDone = true
		e.edit()
	}
	return e.source.Read(p)
}

func TestReplace_KeepsAFileEditedDuringTheReplaceAndIsStale(t *testing.T) {
	writer, root := openWriter(t)
	path := filepath.Join(root, "Doc.pdf")
	if err := os.WriteFile(path, []byte("read by the sync"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseline := domain.FileStat{Path: "Doc.pdf", Hash: domain.HashContent([]byte("read by the sync"))}
	content := &editWhileReading{source: strings.NewReader("from the server"), edit: func() {
		if err := os.WriteFile(path, []byte("typed by the person"), 0o644); err != nil {
			t.Error(err)
		}
	}}

	err := writer.Replace(t.Context(), "Doc.pdf", content, baseline)

	if !errors.Is(err, edit.ErrStale) {
		t.Fatalf("error = %v, want ErrStale", err)
	}
	if got := readFile(t, path); got != "typed by the person" {
		t.Errorf("file = %q, want the edit of the person", got)
	}
	leftovers, err := filepath.Glob(filepath.Join(root, ".Doc.pdf.*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) != 0 {
		t.Errorf("temporary files left: %v", leftovers)
	}
}

func TestReplace_AFileRemovedDuringTheReplaceIsStale(t *testing.T) {
	writer, root := openWriter(t)
	path := filepath.Join(root, "Doc.pdf")
	if err := os.WriteFile(path, []byte("read by the sync"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseline := domain.FileStat{Path: "Doc.pdf", Hash: domain.HashContent([]byte("read by the sync"))}
	content := &editWhileReading{source: strings.NewReader("from the server"), edit: func() {
		if err := os.Remove(path); err != nil {
			t.Error(err)
		}
	}}

	if err := writer.Replace(t.Context(), "Doc.pdf", content, baseline); !errors.Is(err, edit.ErrStale) {
		t.Errorf("error = %v, want ErrStale", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("file stat = %v, want fs.ErrNotExist", err)
	}
}

func TestReplace_WithoutABaselineReplacesTheFile(t *testing.T) {
	writer, root := openWriter(t)
	path := filepath.Join(root, "Doc.pdf")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := writer.Replace(t.Context(), "Doc.pdf", strings.NewReader("new"), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, path); got != "new" {
		t.Errorf("file = %q, want the new content", got)
	}
}

func TestReplace_AFileThatIsStillTheBaselineIsReplaced(t *testing.T) {
	writer, root := openWriter(t)
	path := filepath.Join(root, "Doc.pdf")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseline := domain.FileStat{Path: "Doc.pdf", Hash: domain.HashContent([]byte("old"))}

	if err := writer.Replace(t.Context(), "Doc.pdf", strings.NewReader("new"), baseline); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, path); got != "new" {
		t.Errorf("file = %q, want the new content", got)
	}
}

func TestImport_KeepsAPathCreatedDuringTheImportAndRefuses(t *testing.T) {
	writer, root := openWriter(t)
	path := filepath.Join(root, "Doc.pdf")
	content := &editWhileReading{source: strings.NewReader("from the server"), edit: func() {
		if err := os.WriteFile(path, []byte("made by the person"), 0o644); err != nil {
			t.Error(err)
		}
	}}

	err := writer.Import(t.Context(), "Doc.pdf", content)

	if !errors.Is(err, vault.ErrAlreadyExists) {
		t.Fatalf("error = %v, want ErrAlreadyExists", err)
	}
	if got := readFile(t, path); got != "made by the person" {
		t.Errorf("file = %q, want the file of the person", got)
	}
}

func TestImportAndReplaceRejectCancellationAndInvalidTargets(t *testing.T) {
	writer, root := openWriter(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := writer.Import(ctx, "new.pdf", strings.NewReader("new")); !errors.Is(err, context.Canceled) {
		t.Errorf("import: %v, want cancellation", err)
	}
	if err := writer.Replace(ctx, "new.pdf", strings.NewReader("new"), domain.FileStat{}); !errors.Is(err, context.Canceled) {
		t.Errorf("replace: %v, want cancellation", err)
	}
	if _, err := os.Stat(filepath.Join(root, "new.pdf")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("file after cancellation: %v, want no file", err)
	}
	for _, path := range []string{"../outside", "folder"} {
		if err := writer.Replace(t.Context(), path, strings.NewReader("new"), domain.FileStat{}); err == nil {
			t.Errorf("replaced %q", path)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writer.Replace(t.Context(), "folder", strings.NewReader("new"), domain.FileStat{}); err == nil {
		t.Error("replaced a directory")
	}
	if err := writer.Import(t.Context(), "folder", strings.NewReader("new")); !errors.Is(err, vault.ErrAlreadyExists) {
		t.Errorf("import over a directory: %v, want ErrAlreadyExists", err)
	}
	if err := writer.Import(t.Context(), "../outside", strings.NewReader("new")); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("import outside the vault: %v, want ErrOutside", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
