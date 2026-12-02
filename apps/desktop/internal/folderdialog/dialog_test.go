package folderdialog

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
)

func ensureSchemasForDialogTest(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		return
	}
	dir := filepath.Join(t.TempDir(), "schemas")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gschemas.compiled"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSETTINGS_SCHEMA_DIR", dir)
}

func TestDialogAcquireAndRelease(t *testing.T) {
	d := New(nil)
	if !d.tryAcquire() {
		t.Fatal("first tryAcquire returned false")
	}
	if d.tryAcquire() {
		t.Fatal("second tryAcquire returned true while already open")
	}
	d.release()
	if !d.tryAcquire() {
		t.Fatal("tryAcquire after release returned false")
	}
	d.release()
}

func TestGetFilter(t *testing.T) {
	label, pattern := getFilter([]string{".md", ".epub", ".pdf"})
	if label != ".md, .epub, .pdf" {
		t.Errorf("label = %q, want %q", label, ".md, .epub, .pdf")
	}
	if pattern != "*.md;*.epub;*.pdf" {
		t.Errorf("pattern = %q, want %q", pattern, "*.md;*.epub;*.pdf")
	}
}

func TestChooseReturnsErrChoosingWhenAlreadyOpen(t *testing.T) {
	ensureSchemasForDialogTest(t)

	d := New(nil)
	if !d.tryAcquire() {
		t.Fatal("tryAcquire returned false")
	}
	defer d.release()

	if _, ok, err := d.ChooseFolder(t.Context(), "", ""); ok || !errors.Is(err, machine.ErrChoosing) {
		t.Errorf("ChooseFolder = (%v, %v), want (false, ErrChoosing)", ok, err)
	}
	if _, ok, err := d.ChooseFile(t.Context(), "", "", []string{".md"}); ok || !errors.Is(err, machine.ErrChoosing) {
		t.Errorf("ChooseFile = (%v, %v), want (false, ErrChoosing)", ok, err)
	}
	if _, ok, err := d.ChooseSaveFile(t.Context(), "Save", "note.md", []string{".md"}); ok || !errors.Is(err, machine.ErrChoosing) {
		t.Errorf("ChooseSaveFile = (%v, %v), want (false, ErrChoosing)", ok, err)
	}
}

func TestChooseReturnsErrNoFolderDialogWithoutSchemasOnLinux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux-only schema absence check")
	}
	t.Setenv("GSETTINGS_SCHEMA_DIR", "")
	t.Setenv("XDG_DATA_DIRS", filepath.Join(t.TempDir(), "empty"))

	d := New(nil)
	if _, ok, err := d.ChooseFolder(t.Context(), "", ""); ok || !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseFolder = (%v, %v), want (false, ErrNoFolderDialog)", ok, err)
	}
	if _, ok, err := d.ChooseFile(t.Context(), "", "", nil); ok || !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseFile = (%v, %v), want (false, ErrNoFolderDialog)", ok, err)
	}
	if _, ok, err := d.ChooseSaveFile(t.Context(), "", "", nil); ok || !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseSaveFile = (%v, %v), want (false, ErrNoFolderDialog)", ok, err)
	}
}

func TestChooseWhenApplicationNotStarted(t *testing.T) {
	ensureSchemasForDialogTest(t)
	_ = application.New(application.Options{Name: "folderdialog-test"})

	d := New(nil)
	startDir := t.TempDir()

	if selected, ok, err := d.ChooseFolder(t.Context(), "", startDir); err != nil || ok || selected != "" {
		t.Errorf("ChooseFolder = (%q, %v, %v), want (\"\", false, nil)", selected, ok, err)
	}
	if selected, ok, err := d.ChooseFile(t.Context(), "", startDir, []string{".md", ".txt"}); err != nil || ok || selected != "" {
		t.Errorf("ChooseFile = (%q, %v, %v), want (\"\", false, nil)", selected, ok, err)
	}
	if selected, ok, err := d.ChooseSaveFile(t.Context(), "Save Note", "note.md", []string{".md"}); err != nil || ok || selected != "" {
		t.Errorf("ChooseSaveFile = (%q, %v, %v), want (\"\", false, nil)", selected, ok, err)
	}
}
