package vault_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// A drop that was canceled ends, and nothing is reported as a file that failed.
func TestACanceledDropEndsWithTheCancellation(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, aFolderOfTwo())

	brought, err := bring.Execute(ctx, v, "", []string{"content://held/2"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if len(brought.Errors) != 0 || len(brought.Imported) != 0 {
		t.Errorf("a canceled drop came to %+v", brought)
	}
}

// A drop canceled while a folder is being read leaves what is under it
// outside.
func TestADropCanceledInsideAFolderRestoresNothingBelowIt(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	machine := flawed{handedOver: aFolderOfTwo(), onList: cancel}
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, machine)

	brought, broughtErr := bring.Execute(ctx, v, "", []string{"content://held/1"})
	if broughtErr != nil {
		t.Fatal(broughtErr)
	}

	if len(brought.Imported) != 1 || brought.Imported[0] != "scans" {
		t.Errorf("what landed: %v", brought.Imported)
	}
	for _, name := range []string{"Cover.png", "Kelvin.md"} {
		if _, err := os.Stat(filepath.Join(v.Path, "scans", name)); err == nil {
			t.Errorf("%s arrived after the drop was canceled", name)
		}
	}
	if len(brought.Errors) != 2 {
		t.Errorf("what stayed outside: %v", brought.Errors)
	}
}

// ignoringContext is a set of writers that complete a copy regardless of the
// context state.
type ignoringContext struct{ vaultwriter.VaultWriters }

func (i ignoringContext) OpenFolderWriter(v domain.Vault) (vaultport.FolderWriter, error) {
	w, err := i.VaultWriters.OpenFolderWriter(v)
	return deaf{w}, err
}

type deaf struct{ vaultport.FolderWriter }

func (d deaf) Import(ctx context.Context, to string, r io.Reader) error {
	return d.FolderWriter.Import(context.WithoutCancel(ctx), to, r)
}

// Files under a folder are not brought once the drop is canceled, whatever the
// vault would do with them.
func TestNothingBelowAFolderIsBroughtOnceTheDropIsCanceled(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	machine := flawed{handedOver: aFolderOfTwo(), onList: cancel}
	bring := vaults.NewImport(ignoringContext{vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}}, machine)

	brought, broughtErr := bring.Execute(ctx, v, "", []string{"content://held/1"})
	if broughtErr != nil {
		t.Fatal(broughtErr)
	}

	if len(brought.Imported) != 1 {
		t.Errorf("what landed: %v", brought.Imported)
	}
}

// A drop canceled after one handle ended keeps what that one brought, and the
// rest is not tried.
func TestADropCanceledAfterOneHandleReportsWhatArrived(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	machine := flawed{handedOver: aFolderOfTwo(), onList: cancel}
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, machine)

	brought, err := bring.Execute(ctx, v, "", []string{"content://held/1", "content://held/3"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if len(brought.Imported) != 1 || brought.Imported[0] != "scans" {
		t.Errorf("what landed: %v", brought.Imported)
	}
}
