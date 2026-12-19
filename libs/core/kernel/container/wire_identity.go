package container

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	windowidentity "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/kitpdf"
	licensingadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/licensing"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func openIdentityUseCases(install pluginInstall, vaultDeps vaultwiring.Parts, res *Resources, dialog editor.PathDialog) *windowidentity.UseCases {
	if install.Keys.Store == nil || res.Stores.Chains == nil {
		return nil
	}
	entropy := vaultwiring.GetEntropy()
	deps := identity.NewDeps(install.Keys.Store, getDeviceName(res), vaultDeps.Clock, entropy).
		WithProgress(res.Stores.Progress).WithChains(res.Stores.Chains).WithCreateLock(install.Keys.CreateLock)
	links := devicelink.NewDeps(identity.NewStoredIdentity(deps), getDeviceName(res), vaultDeps.Clock, entropy, res.links)
	return &windowidentity.UseCases{
		Identity: windowidentity.IdentityUseCases{
			Get:           identity.NewGetIdentity(deps),
			GenerateWords: identity.NewGenerateRecoveryWords(deps),
			Create:        identity.NewCreateIdentity(deps),
			Delete:        identity.NewDeleteIdentity(deps),
			StartRestore:  identity.NewStartRestore(deps),
		},
		Kit: windowidentity.KitUseCases{
			Save:    identity.NewSaveRecoveryKit(deps, kitpdf.NewSaver(dialog)),
			Restore: identity.NewStartRestoreFromKit(deps),
		},
		Link: windowidentity.LinkUseCases{
			Start:  devicelink.NewStartLink(links),
			Get:    devicelink.NewGetLink(links),
			Decide: devicelink.NewDecideLink(links),
			Cancel: devicelink.NewCancelLink(links),
		},
		Account: windowidentity.AccountUseCases{
			ConfirmJoin: devicelink.NewConfirmJoin(links),
			List:        devicelink.NewListDevices(links),
			Revoke:      devicelink.NewRevokeDevice(links),
		},
	}
}

func openAccount(res *Resources) *identity.Account {
	return identity.NewAccount(func() pluginport.KeyStore { return res.Stores.Keys }, getDeviceName(res), GetClock(res), vaultwiring.GetEntropy(), res.Stores.Progress, res.Stores.Chains)
}

func openAccountLink(res *Resources, account *identity.Account, registry *plugin.Registry) *devicelink.AccountLink {
	deps := devicelink.NewDeps(identity.NewAccountIdentity(account), getDeviceName(res), GetClock(res), vaultwiring.GetEntropy(), res.links)
	return devicelink.NewAccountLink(deps.WithRevokeAnswerers(revokeAnswerers{registry: registry}))
}

// revokeAnswerers lists the enabled plugins with the permission identity:revoke, which a pending revoke waits for.
type revokeAnswerers struct{ registry *plugin.Registry }

func (a revokeAnswerers) ListRevokeAnswerers() []string {
	return a.registry.ListEnabledWithPermission(manifest.PermissionIdentityRevoke)
}

func openWindowIdentityUseCases(install pluginInstall, exec *PluginExecution, vaultDeps vaultwiring.Parts, res *Resources, dialog editor.PathDialog) *windowidentity.UseCases {
	use := openIdentityUseCases(install, vaultDeps, res, dialog)
	if use != nil {
		use.Identity.Delete = use.Identity.Delete.WithCleanup(identity.NewRemoveAbsentFiles(exec.Runtime.Listing, vaultDeps.AbsentFiles).Execute)
	}
	return use
}

func getDeviceName(res *Resources) identity.DeviceName {
	if res.Stores.Names != nil {
		return res.Stores.Names
	}
	return licensingadapter.NewAdapter(nil)
}
