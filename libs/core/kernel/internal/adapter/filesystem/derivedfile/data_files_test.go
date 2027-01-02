package derivedfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func TestDataFilesRequireAnAreaAndAnExistingVault(t *testing.T) {
	files := DataFiles{}
	ctx := t.Context()
	v := domain.Vault{Path: t.TempDir()}
	if _, err := files.Stat(ctx, v, "name"); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("stat without area = %v", err)
	}
	if _, err := files.Open(ctx, v, "name"); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("open without area = %v", err)
	}
	if err := files.Write(ctx, v, "name", strings.NewReader("text")); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("write without area = %v", err)
	}
	if err := files.Remove(ctx, v, "name"); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("remove without area = %v", err)
	}
	v.Path = filepath.Join(v.Path, "missing")
	if _, err := files.List(ctx, v, "area"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("list from missing vault = %v", err)
	}
	if _, err := files.Claim(ctx, v, "area"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("claim from missing vault = %v", err)
	}
}

func TestDataFilesDistinguishDirectoriesAndMissingFiles(t *testing.T) {
	files := DataFiles{}
	ctx := t.Context()
	v := domain.Vault{Path: t.TempDir()}
	if _, err := files.Stat(ctx, v, "area/missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file = %v", err)
	}
	if err := files.Write(ctx, v, "area/sub/file", strings.NewReader("text")); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Stat(ctx, v, "area/sub"); !errors.Is(err, edit.ErrIsFolder) {
		t.Errorf("directory = %v", err)
	}
	if _, err := files.List(ctx, v, "area/sub/file"); err == nil {
		t.Error("listing a regular file succeeded")
	}
	if err := files.Write(ctx, v, "area/sub", strings.NewReader("text")); err == nil {
		t.Error("replacing a directory with a file succeeded")
	}
}

func TestDataFilesOmitEntriesOutsideTheArea(t *testing.T) {
	files := DataFiles{}
	ctx := t.Context()
	v := domain.Vault{Path: t.TempDir()}
	if err := files.Write(ctx, v, "area/file", strings.NewReader("text")); err != nil {
		t.Fatal(err)
	}
	area := filepath.Join(v.Path, ".numen", "area")
	if err := os.Symlink(v.Path, filepath.Join(area, "outside")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(".", filepath.Join(area, "folder")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(area, "missing")); err != nil {
		t.Fatal(err)
	}
	list, err := files.List(ctx, v, "area")
	if err != nil || len(list) != 1 || list[0].Path != "area/file" {
		t.Errorf("list = %v, %v, want only area/file", list, err)
	}
}
