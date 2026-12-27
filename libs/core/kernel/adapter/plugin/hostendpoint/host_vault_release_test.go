package hostendpoint

import (
	"path/filepath"
	"slices"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	vaultapi "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type ignoredChanges struct{}

func (ignoredChanges) Publish(window.Change) {}

// windowRuntime is the vault of a window that tells no view of a change.
type windowRuntime struct{ *windowsession.Runtime }

func (r windowRuntime) UpdateVault(v domain.Vault) { r.Runtime.UpdateVault(v, ignoredChanges{}) }

type folderAsHome string

func (h folderAsHome) GetHomeFolder() (string, error) { return string(h), nil }

func TestAPluginMakesTheShownVaultItManagesAVaultAnyoneMayWrite(t *testing.T) {
	list := appstate.OpenAt(filepath.Join(t.TempDir(), "vaults.json"))
	add := vault.NewAdd(vaultreader.Identity{}, list, list, list, testsupport.NewClock(), folderAsHome(t.TempDir()))
	food, err := add.ExecuteManaged(t.TempDir(), "Food", "md.numen.a")
	if err != nil {
		t.Fatal(err)
	}
	runtime := &windowsession.Runtime{}
	runtime.SetVault(food)
	access := vaultapi.NewListAccess(
		vault.NewAddPluginVault(add, windowRuntime{runtime}), nil, vault.Remove{}, windowsession.OpenPluginVault{},
		registry.FolderCheck{}, runtime.GetCurrentVault,
	)
	client, _, _ := newArrangeClient(t, access, manifest.PermissionVaultManage)

	// The second call adds an ordinary vault of the list again, which changes nothing.
	for range 2 {
		res, err := client.AddVault(t.Context(), connect.NewRequest(&v1.AddVaultRequest{Path: food.Path, Name: "Food"}))
		if err != nil {
			t.Fatal(err)
		}

		if one := res.Msg.GetVault(); res.Msg.GetError() != 0 || one.GetId() != string(food.ID) || one.GetManagedBy() != "" {
			t.Errorf("the answer was %v, want %s with no manager", res.Msg, food.ID)
		}
		ordinary := domain.Vault{ID: food.ID, Name: "Food", Path: food.Path}
		if shown := runtime.GetCurrentVault(); shown != ordinary {
			t.Errorf("the window shows %+v, want %+v", shown, ordinary)
		}
		if listed, err := list.List(); err != nil || !slices.Equal(listed, []domain.Vault{ordinary}) {
			t.Errorf("list = %+v, error = %v, want only %+v", listed, err, ordinary)
		}
	}
}
