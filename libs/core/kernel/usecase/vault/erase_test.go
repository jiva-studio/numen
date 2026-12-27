package vault_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// bin is the place this machine keeps deleted files.
type bin struct {
	moved []string
	fails error
	steps *[]string
}

func (b *bin) MoveToTrash(path string) error {
	b.moved = append(b.moved, path)
	if b.steps != nil {
		*b.steps = append(*b.steps, "trash")
	}
	return b.fails
}

// erasure is an erase over a registry: the erase, the trash it moves folders to, the index it forgets them in and
// the steps both took, in order.
type erasure struct {
	erase vaults.Erase
	trash *bin
	index *indexRows
	steps *[]string
}

func newErase(registry *appstate.VaultRegistry) erasure {
	steps := &[]string{}
	trash := &bin{steps: steps}
	index := &indexRows{steps: steps}
	return erasure{erase: vaults.NewErase(
		vaultreader.Identity{},
		trash,
		vaults.NewUnregister(registry, registry, index),
	), trash: trash, index: index, steps: steps}
}

func TestEraseTrashesTheFolderBeforeForgettingIt(t *testing.T) {
	t.Parallel()
	_, removed, registry := twoVaults(t)
	erasing := newErase(registry)
	erase, trash, index, steps := erasing.erase, erasing.trash, erasing.index, erasing.steps

	res, err := erase.Execute(t.Context(), removed)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsTrashed {
		t.Error("the folder went to the trash and the erasure says it did not")
	}

	if !slices.Equal(*steps, []string{"trash", "forget"}) {
		t.Errorf("what happened, in order: %v", *steps)
	}
	if !slices.Equal(trash.moved, []string{removed.Path}) {
		t.Errorf("trashed %v, want %s", trash.moved, removed.Path)
	}
	if !slices.Equal(index.unregistered, []domain.VaultID{removed.ID}) {
		t.Errorf("forgot %v, want %s", index.unregistered, removed.ID)
	}
	if _, found, err := registry.FindVault(string(removed.ID)); err != nil || found {
		t.Errorf("the vault is still on the list: %v %v", found, err)
	}
}

func TestErase_RejectsFolderWithoutIdentity(t *testing.T) {
	t.Parallel()
	_, removed, registry := twoVaults(t)
	erasing := newErase(registry)
	erase, trash, index := erasing.erase, erasing.trash, erasing.index

	// The folder at the path a registry entry names is some other folder now.
	if err := os.RemoveAll(filepath.Join(removed.Path, ".numen")); err != nil {
		t.Fatal(err)
	}

	if _, err := erase.Execute(t.Context(), removed); !errors.Is(err, vaultdomain.ErrUnreadable) {
		t.Fatalf("a folder that is not the vault was answered %v", err)
	}
	if len(trash.moved) != 0 {
		t.Errorf("trashed %v", trash.moved)
	}
	if len(index.unregistered) != 0 {
		t.Errorf("forgot %v", index.unregistered)
	}
	if _, found, err := registry.FindVault(string(removed.ID)); err != nil || !found {
		t.Errorf("the vault left the list: %v %v", found, err)
	}
}

func TestAFolderThatIsMissingIsForgottenAndNothingIsTrashed(t *testing.T) {
	t.Parallel()
	_, removed, registry := twoVaults(t)
	erasing := newErase(registry)
	erase, trash, index := erasing.erase, erasing.trash, erasing.index

	if err := os.RemoveAll(removed.Path); err != nil {
		t.Fatal(err)
	}

	res, err := erase.Execute(t.Context(), removed)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsTrashed {
		t.Error("nothing was there to trash and the erasure says the folder went")
	}
	if len(trash.moved) != 0 {
		t.Errorf("trashed %v, and there was nothing there", trash.moved)
	}
	if !slices.Equal(index.unregistered, []domain.VaultID{removed.ID}) {
		t.Errorf("forgot %v, want %s", index.unregistered, removed.ID)
	}
	if _, found, err := registry.FindVault(string(removed.ID)); err != nil || found {
		t.Errorf("the vault is still on the list: %v %v", found, err)
	}
}

func TestErase_RejectsOnlyVaultBeforeTouchingFolder(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)
	only, err := add.Execute(folder(t, "personal"), "")
	if err != nil {
		t.Fatal(err)
	}
	erasing := newErase(registry)
	erase, trash := erasing.erase, erasing.trash

	if _, err := erase.Execute(t.Context(), only); !errors.Is(err, vaultdomain.ErrLastVault) {
		t.Fatalf("the last vault was answered %v", err)
	}
	if len(trash.moved) != 0 {
		t.Errorf("trashed %v", trash.moved)
	}
	if _, err := os.Stat(only.Path); err != nil {
		t.Errorf("the folder is gone: %v", err)
	}
}

func TestEraseTouchesNothingWhenTheFolderCannotBeRead(t *testing.T) {
	t.Parallel()
	_, removed, registry := twoVaults(t)
	index := &indexRows{}
	trash := &bin{}
	erase := vaults.NewErase(
		failingIdentity{checkReadable: errFailed},
		trash,
		vaults.NewUnregister(registry, registry, index),
	)

	res, err := erase.Execute(t.Context(), removed)
	if !errors.Is(err, vaultdomain.ErrUnreadable) || !errors.Is(err, errFailed) {
		t.Fatalf("want ErrUnreadable and its cause, got %v", err)
	}
	if res.IsTrashed || len(trash.moved) != 0 || len(index.unregistered) != 0 {
		t.Errorf("trashed %v, unregistered %v, result %+v", trash.moved, index.unregistered, res)
	}
}

func TestEraseTouchesNothingWhenTheIdentityCannotBeRead(t *testing.T) {
	t.Parallel()
	_, removed, registry := twoVaults(t)
	index := &indexRows{}
	trash := &bin{}
	erase := vaults.NewErase(
		failingIdentity{vaultID: func(string) (domain.VaultID, bool, error) { return "", false, errFailed }},
		trash,
		vaults.NewUnregister(registry, registry, index),
	)

	_, err := erase.Execute(t.Context(), removed)
	if !errors.Is(err, errFailed) || errors.Is(err, vaultdomain.ErrUnreadable) {
		t.Fatalf("want the rejection itself back, got %v", err)
	}
	if len(trash.moved) != 0 || len(index.unregistered) != 0 {
		t.Errorf("trashed %v, unregistered %v", trash.moved, index.unregistered)
	}
}

// Both halves of what a folder must carry are checked: that it carries an
// identity, and that it is this vault's.
func TestErase_RejectsFolderWithOtherIdentity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		answers func(vanished domain.Vault) (domain.VaultID, bool)
	}{
		{"carries none", func(missing domain.Vault) (domain.VaultID, bool) { return missing.ID, false }},
		{"carries another", func(domain.Vault) (domain.VaultID, bool) { return "01OTHER", true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, removed, registry := twoVaults(t)
			index := &indexRows{}
			trash := &bin{}
			erase := vaults.NewErase(
				failingIdentity{vaultID: func(string) (domain.VaultID, bool, error) {
					id, does := tc.answers(removed)
					return id, does, nil
				}},
				trash,
				vaults.NewUnregister(registry, registry, index),
			)

			if _, err := erase.Execute(t.Context(), removed); !errors.Is(err, vaultdomain.ErrUnreadable) {
				t.Fatalf("want ErrUnreadable, got %v", err)
			}
			if len(trash.moved) != 0 || len(index.unregistered) != 0 {
				t.Errorf("trashed %v, unregistered %v", trash.moved, index.unregistered)
			}
		})
	}
}

func TestAFolderThatCannotBeTrashedStaysOnTheList(t *testing.T) {
	t.Parallel()
	_, removed, registry := twoVaults(t)
	erasing := newErase(registry)
	erase, trash, index := erasing.erase, erasing.trash, erasing.index
	trash.fails = errFailed

	res, err := erase.Execute(t.Context(), removed)
	if !errors.Is(err, errFailed) {
		t.Fatalf("want the rejection back, got %v", err)
	}
	if res.IsTrashed || len(index.unregistered) != 0 {
		t.Errorf("result %+v, unregistered %v", res, index.unregistered)
	}
	if _, found, err := registry.FindVault(string(removed.ID)); err != nil || !found {
		t.Errorf("the vault left the list: %v %v", found, err)
	}
}

type failingConfirmation struct{ err error }

func (c failingConfirmation) ConfirmErase(domain.Vault) (bool, error) { return false, c.err }

func TestAnEraseWhoseConfirmationFailsTouchesNothing(t *testing.T) {
	t.Parallel()
	_, second, registry := twoVaults(t)
	erasing := newErase(registry)

	res, err := vaults.NewEraseByName(registry, erasing.erase).ExecuteByName(t.Context(), second.Name, failingConfirmation{err: errFailed})

	if !errors.Is(err, errFailed) {
		t.Errorf("the error is %v, want the one of the confirmation", err)
	}
	if res.Vault.ID != second.ID || res.IsTrashed {
		t.Errorf("the result is %+v, want the vault %s untouched", res, second.ID)
	}
	if len(erasing.trash.moved) != 0 {
		t.Errorf("the trash took %v", erasing.trash.moved)
	}
}

type answeredConfirmation bool

func (c answeredConfirmation) ConfirmErase(domain.Vault) (bool, error) { return bool(c), nil }

func TestADeclinedEraseReturnsTheVaultAndTouchesNothing(t *testing.T) {
	t.Parallel()
	_, second, registry := twoVaults(t)
	erasing := newErase(registry)

	res, err := vaults.NewEraseByName(registry, erasing.erase).ExecuteByName(t.Context(), second.Name, answeredConfirmation(false))

	if err == nil {
		t.Error("a declined erase reported no error")
	}
	if res.Vault.ID != second.ID || res.IsTrashed {
		t.Errorf("the result is %+v, want the vault %s untouched", res, second.ID)
	}
	if len(erasing.trash.moved) != 0 {
		t.Errorf("the trash took %v", erasing.trash.moved)
	}
}
