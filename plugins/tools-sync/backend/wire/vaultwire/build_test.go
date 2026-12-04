package vaultwire

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/unlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/vaultstatus"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog/cataloglog"
)

// testVaults are the methods over the use cases the tests build from the dependencies of a pass, as the service does.
type testVaults struct {
	*Vaults
	listing listvaults.Deps
}

func newVaults(deps syncvault.Deps, heads preview.Heads) *testVaults {
	catalogDeps := catalog.Deps{
		Log: cataloglog.Deps{Catalog: deps.CatalogAccess, Format: deps.CatalogFormat, Chain: deps.Chain, Crypto: deps.Crypto, Identity: deps.Identity, Journals: deps.Restore.Mirror},
		Host: deps.Host, State: deps.State, Cloud: deps.Cloud, Challenges: deps.Challenges, Forget: deps.Forget, Health: deps.Health,
		Random: deps.Random, Locker: deps.Locker,
	}
	listing := listvaults.Deps{
		Host: deps.Host, Links: deps.State, Records: deps.State, Statuses: deps.Progress, Crypto: deps.Crypto, Locker: deps.Locker, Cloud: deps.Cloud,
		Pending: nil, Downloads: nil, Uploads: nil,
	}
	deleting := catalog.NewDeleteCloudVault(catalogDeps, share.NewCloseShares(share.Deps{
		Shares: deps.Shares, ReaderChains: deps.ReaderChains, ShareFormat: deps.ShareFormat, Revisions: deps.Revisions, RevisionFormat: deps.RevisionFormat, Chain: deps.Chain, Crypto: deps.Crypto,
		Identity: deps.Identity, Links: deps.State, States: deps.ShareStates, OwnedShares: deps.OwnedShares, Health: deps.Health, Clock: deps.Clock, Random: deps.Random,
	}))
	return &testVaults{
		Vaults: New(
			NewVaultList(listvaults.NewListVaults(listing), vaultstatus.NewGetStatus(vaultstatus.Deps{Identity: deps.Identity, Chain: deps.Chain, Host: deps.Host, Statuses: deps.Progress})),
			NewConnections(catalog.NewListRemoteVaults(catalogDeps), catalog.NewConnectVault(catalogDeps), preview.NewPreviewConnect(preview.Deps{Heads: heads, Host: deps.Host})),
			NewRemovals(unlink.NewStopSync(unlink.Deps{Links: deps.State, Forget: deps.Forget, Vaults: deps.Vaults, Cloud: deleting, Locker: deps.Locker}), deleting),
		),
		listing: listing,
	}
}

func (v *testVaults) SetDeletions(pending ports.PausedStore, resolve *deletions.ResolveDeletions) {
	v.listing.Pending = pending
	v.SetList(listvaults.NewListVaults(v.listing))
	v.SetResolver(resolve)
}
