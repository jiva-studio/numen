package vault_test

import (
	"errors"
	"slices"
	"testing"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// updatedVaults records the vaults the window was given.
type updatedVaults struct{ updated []domain.Vault }

func (u *updatedVaults) UpdateVault(v domain.Vault) { u.updated = append(u.updated, v) }

func checkVaultList(t *testing.T, registry *appstate.VaultRegistry, want ...domain.Vault) {
	t.Helper()
	listed, err := registry.List()
	if err != nil || !slices.Equal(listed, want) {
		t.Errorf("list = %+v, error = %v, want %+v", listed, err, want)
	}
}

func TestAPluginThatAddsAVaultItManagesWithNoManagerMakesItOrdinary(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)
	food, err := add.ExecuteManaged(folder(t, "Food"), "Food", managingPlugin)
	if err != nil {
		t.Fatal(err)
	}
	shown := &updatedVaults{}

	released, err := vaults.NewAddPluginVault(add, shown).Execute(vaultdomain.WithCaller(t.Context(), managingPlugin), food.Path, "Food", "")

	ordinary := domain.Vault{ID: food.ID, Name: "Food", Path: food.Path}
	if err != nil || released != ordinary {
		t.Errorf("released = %+v, error = %v, want %+v", released, err, ordinary)
	}
	checkVaultList(t, registry, ordinary)
	if !slices.Equal(shown.updated, []domain.Vault{ordinary}) {
		t.Errorf("the window was given %+v, want %+v once", shown.updated, ordinary)
	}
}

func TestAVaultStaysManagedWhenAnotherCallerAddsIt(t *testing.T) {
	t.Parallel()
	for name, caller := range map[string]string{"another plugin": "md.numen.tools.link", "no plugin": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			add, registry := newAdd(t)
			food, err := add.ExecuteManaged(folder(t, "Food"), "Food", managingPlugin)
			if err != nil {
				t.Fatal(err)
			}
			shown := &updatedVaults{}

			added, err := vaults.NewAddPluginVault(add, shown).Execute(vaultdomain.WithCaller(t.Context(), caller), food.Path, "Food", "")

			if err != nil || added != food || len(shown.updated) != 0 {
				t.Errorf("added = %+v, error = %v, the window was given %+v, want %+v and nothing", added, err, shown.updated, food)
			}
			checkVaultList(t, registry, food)
		})
	}
}

func TestAPluginAddsANewFolderWithOrWithoutAManager(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)
	addPlugin := vaults.NewAddPluginVault(add, &updatedVaults{})
	ctx := vaultdomain.WithCaller(t.Context(), managingPlugin)

	managed, managedErr := addPlugin.Execute(ctx, folder(t, "Food"), "Food", managingPlugin)
	ordinary, ordinaryErr := addPlugin.Execute(ctx, folder(t, "Home"), "Home", "")

	if err := errors.Join(managedErr, ordinaryErr); err != nil {
		t.Fatal(err)
	}
	if managed.ManagedBy != managingPlugin || ordinary.ManagedBy != "" {
		t.Errorf("managers = %q and %q, want %q and none", managed.ManagedBy, ordinary.ManagedBy, managingPlugin)
	}
	checkVaultList(t, registry, managed, ordinary)
}
