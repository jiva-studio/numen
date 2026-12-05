package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	windowidentity "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/kitpdf"
	licensingadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/licensing"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

func openIdentityUseCases(install pluginInstall, vaultDeps vaultwiring.Parts, res *Resources, dialog editor.PathDialog) *windowidentity.UseCases {
	if install.Keys.Store == nil || res.Stores.Chains == nil {
		return nil
	}
	entropy := vaultwiring.GetEntropy()
	deps := identity.NewDeps(install.Keys.Store, licensingadapter.NewAdapter(nil), vaultDeps.Clock, entropy).
		WithProgress(res.Stores.Progress).WithChains(res.Stores.Chains).WithCreateLock(install.Keys.CreateLock)
	links := devicelink.NewDeps(identity.NewStoredIdentity(deps), licensingadapter.NewAdapter(nil), vaultDeps.Clock, entropy, res.links)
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
	return identity.NewAccount(func() pluginport.KeyStore { return res.Stores.Keys }, licensingadapter.NewAdapter(nil), GetClock(res), vaultwiring.GetEntropy(), res.Stores.Progress, res.Stores.Chains)
}

func openAccountLink(res *Resources, account *identity.Account) *devicelink.AccountLink {
	return devicelink.NewAccountLink(devicelink.NewDeps(identity.NewAccountIdentity(account), licensingadapter.NewAdapter(nil), GetClock(res), vaultwiring.GetEntropy(), res.links))
}

// clearIdentityAbsentFiles returns what removes the registry entries of the plugins whose backend requires the identity,
// in every vault: with no identity those plugins cannot fill them. It returns nil where there is no registry.
func clearIdentityAbsentFiles(plugins installedPlugins, absent vaultport.AbsentFiles) func(context.Context) error {
	if absent == nil {
		return nil
	}
	return func(ctx context.Context) error {
		var providers []string
		for _, discovered := range plugins.ListPlugins() {
			if discovered.Manifest.Backend.HasRequirement(manifest.RequirementIdentity) {
				providers = append(providers, discovered.Manifest.ID)
			}
		}
		if len(providers) == 0 {
			return nil
		}
		return absent.RemoveAbsentFilesOfProviders(ctx, providers)
	}
}

// openWindowIdentityUseCases returns the identity use cases of a window, where deleting the identity also removes the
// registry entries that only the identity made fillable.
func openWindowIdentityUseCases(install pluginInstall, exec *PluginExecution, vaultDeps vaultwiring.Parts, res *Resources, dialog editor.PathDialog) *windowidentity.UseCases {
	use := openIdentityUseCases(install, vaultDeps, res, dialog)
	if use != nil {
		use.Identity.Delete = use.Identity.Delete.WithCleanup(clearIdentityAbsentFiles(exec.Runtime.Listing, vaultDeps.AbsentFiles))
	}
	return use
}
