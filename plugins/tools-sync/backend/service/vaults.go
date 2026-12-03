package service

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/unlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/vaultstatus"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/vaultwire"
)

func newCatalogDeps(deps syncvault.Deps) catalog.Deps {
	return catalog.Deps{
		Catalog: deps.CatalogAccess, Format: deps.CatalogFormat, Chain: deps.Chain, Crypto: deps.Crypto, Identity: deps.Identity, Host: deps.Host, State: deps.State,
		Journals: deps.Restore.Mirror, Cloud: deps.Cloud, Challenges: deps.Challenges, Forget: deps.Forget, Health: deps.Health,
		Random: deps.Random, Locker: deps.Locker,
	}
}

func newListing(deps syncvault.Deps) listvaults.Deps {
	return listvaults.Deps{
		Host: deps.Host, Links: deps.State, Records: deps.State, Statuses: deps.Progress, Crypto: deps.Crypto, Locker: deps.Locker, Cloud: deps.Cloud,
		Pending: nil, Downloads: nil, Uploads: nil,
	}
}

func newVaults(deps syncvault.Deps, listing listvaults.Deps, heads preview.Heads) *vaultwire.Vaults {
	catalogDeps := newCatalogDeps(deps)
	deleting := catalog.NewDeleteCloudVault(catalogDeps, share.NewCloseShares(newShareDeps(deps)))
	return vaultwire.New(
		vaultwire.NewVaultList(
			listvaults.NewListVaults(listing),
			vaultstatus.NewGetStatus(vaultstatus.Deps{Identity: deps.Identity, Chain: deps.Chain, Host: deps.Host, Statuses: deps.Progress}),
		),
		vaultwire.NewConnections(
			catalog.NewListRemoteVaults(catalogDeps), catalog.NewConnectVault(catalogDeps), preview.NewPreviewConnect(preview.Deps{Heads: heads, Host: deps.Host}),
		),
		vaultwire.NewRemovals(
			unlink.NewStopSync(unlink.Deps{Links: deps.State, Forget: deps.Forget, Vaults: deps.Vaults, Cloud: deleting, Locker: deps.Locker}), deleting,
		),
	)
}
