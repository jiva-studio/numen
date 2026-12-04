package file_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const managingPlugin = "md.numen.tools.sync"

func TestCreateFolder_RefusesAVaultAnotherPluginManagesAndCreatesNothing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	managed := domain.Vault{ID: "01JTESTVAULT", Name: "Food", Path: root, ManagedBy: managingPlugin}
	create := file.NewCreateFolder(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, nil)

	err := create.Execute(t.Context(), managed, "Dinner")

	if !errors.Is(err, vaultdomain.ErrReadOnly) {
		t.Errorf("error = %v, want ErrReadOnly", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "Dinner")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the folder exists after a refused create: %v", statErr)
	}
}

func TestCreateFolder_AllowsTheManagingPlugin(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	managed := domain.Vault{ID: "01JTESTVAULT", Name: "Food", Path: root, ManagedBy: managingPlugin}
	create := file.NewCreateFolder(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, nil)

	if err := create.Execute(vaultdomain.WithCaller(t.Context(), managingPlugin), managed, "Dinner"); err != nil {
		t.Errorf("error = %v", err)
	}
}

func TestCreateFileRefusesAVaultAnotherPluginManages(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	managed := domain.Vault{ID: "01JTESTVAULT", Name: "Food", Path: root, ManagedBy: managingPlugin}

	err := newCreateFile().Execute(t.Context(), managed, "Dinner.md", []byte("# Dinner\n"))

	if !errors.Is(err, vaultdomain.ErrReadOnly) {
		t.Errorf("error = %v, want ErrReadOnly", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "Dinner.md")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the file exists after a refused create: %v", statErr)
	}
}

func TestCreateFileAllowsTheManagingPlugin(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	managed := domain.Vault{ID: "01JTESTVAULT", Name: "Food", Path: root, ManagedBy: managingPlugin}
	ctx := vaultdomain.WithCaller(t.Context(), managingPlugin)

	if err := newCreateFile().Execute(ctx, managed, "Dinner.md", []byte("# Dinner\n")); err != nil {
		t.Errorf("error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Dinner.md")); err != nil {
		t.Errorf("the managing plugin's file is not there: %v", err)
	}
}

func TestPlaceStagedFileRefusesAVaultAnotherPluginManages(t *testing.T) {
	t.Parallel()
	managed := vaulttest.NewVault(t, nil)
	managed.ManagedBy = managingPlugin

	_, err := newPlaceStaged().Execute(t.Context(), managed, stagedDinner())

	if !errors.Is(err, vaultdomain.ErrReadOnly) {
		t.Errorf("error = %v, want ErrReadOnly", err)
	}
	if _, statErr := os.Stat(filepath.Join(managed.Path, "Dinner.pdf")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the file exists after a refused placement: %v", statErr)
	}
}

func TestPlaceStagedFileAllowsTheManagingPlugin(t *testing.T) {
	t.Parallel()
	managed := vaulttest.NewVault(t, nil)
	managed.ManagedBy = managingPlugin
	ctx := vaultdomain.WithCaller(t.Context(), managingPlugin)

	if _, err := newPlaceStaged().Execute(ctx, managed, stagedDinner()); err != nil {
		t.Errorf("error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(managed.Path, "Dinner.pdf")); err != nil {
		t.Errorf("the managing plugin's file is not there: %v", err)
	}
}

func newCreateFile() file.CreateFile {
	return file.NewCreateFile(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, indexNothing)
}

func newPlaceStaged() *file.PlaceStagedFile {
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	return file.NewPlaceStaged(file.NewHashFile(vaultreader.Readers{}, writers), file.NewScanFiles(indexNothing), writers)
}

func stagedDinner() file.PlaceInput {
	content := []byte("%PDF-1.7 dinner menu")
	return file.PlaceInput{Path: "Dinner.pdf", Staged: bytes.NewReader(content), ExpectedHash: domain.HashContent(content)}
}

func indexNothing(context.Context, domain.Vault, []string) error { return nil }
