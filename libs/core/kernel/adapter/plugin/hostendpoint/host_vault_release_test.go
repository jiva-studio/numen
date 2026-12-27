package hostendpoint

import (
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	vaultapi "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type ignoredChanges struct{}

func (ignoredChanges) Publish(window.Change) {}

func TestAPluginMakesTheShownVaultItManagesAVaultAnyoneMayWrite(t *testing.T) {
	list := appstate.OpenAt(filepath.Join(t.TempDir(), "vaults.json"))
	food := domain.Vault{ID: "v2", Name: "Food", Path: "/vaults/Food", ManagedBy: "md.numen.a"}
	if err := list.Save(food); err != nil {
		t.Fatal(err)
	}
	runtime := &windowsession.Runtime{}
	runtime.SetVault(food)
	access := vaultapi.NewListAccess(
		nil, nil, vault.Remove{}, windowsession.OpenPluginVault{}, windowsession.NewReleaseVault(list, list, runtime, ignoredChanges{}),
		registry.FolderCheck{}, runtime.GetCurrentVault,
	)
	client, _, _ := newArrangeClient(t, access, manifest.PermissionVaultManage)

	res, err := client.AddVault(t.Context(), connect.NewRequest(&v1.AddVaultRequest{Path: "/vaults/Food", Name: "Food"}))
	if err != nil {
		t.Fatal(err)
	}

	if one := res.Msg.GetVault(); res.Msg.GetError() != 0 || one.GetId() != "v2" || one.GetManagedBy() != "" {
		t.Errorf("the answer was %v, want v2 with no manager", res.Msg)
	}
	if shown := runtime.GetCurrentVault(); shown.ID != "v2" || shown.ManagedBy != "" {
		t.Errorf("the window shows %+v, want v2 with no manager", shown)
	}
}
