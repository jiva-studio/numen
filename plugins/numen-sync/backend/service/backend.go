// Package service is the composition root of Numen Sync: it builds the adapters and the use cases, keeps the sign-in
// and the sync running, and answers the methods of the settings view.
package service

import (
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/listheads"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/unlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/datawire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/downloadwire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/identitywire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/invitewire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/lifecyclewire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/providerwire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/sharewire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/subscriptionwire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/vaultwire"
)

// Backend answers the methods of the settings view, each group of them through the handlers of its area.
type Backend struct {
	Lifecycle      *lifecyclewire.Lifecycle
	listing        listvaults.Deps
	catalogs       groups.Catalogs
	cloudVaults    *providerwire.CloudVaults
	Vaults         *vaultwire.Vaults
	Downloads      *downloadwire.Downloads
	Data           *datawire.Data
	Shares         *sharewire.Shares
	ReceivedShares *sharewire.ReceivedShares
	Invites        *invitewire.Invites
	Subscription   *subscriptionwire.Subscription
	Identity       *identitywire.Identity
}

// NewBackend returns the backend over the dependencies of a pass.
func NewBackend(deps assembly.Deps) *Backend {
	heads := listheads.NewListHeads(listheads.Deps{Keys: catalog.NewListVaultKeys(deps.Catalogs.NewCatalogDeps()), Heads: deps.Keys.NewListVaultHeads()})
	listing, shares := deps.VaultList.NewListing(), deps.Shares.NewShareUses(deps.VaultList.Host)
	return &Backend{
		Lifecycle: lifecyclewire.New(), Downloads: nil, Data: nil, Invites: nil, listing: listing, catalogs: deps.Catalogs, cloudVaults: nil,
		Vaults: vaultwire.New(
			vaultwire.NewVaultList(deps.VaultList.NewVaultListUses(listing)),
			vaultwire.NewConnections(deps.Catalogs.NewConnectionUses(heads)),
			vaultwire.NewRemovals(deps.Catalogs.NewRemovalUses(share.NewCloseShares(deps.Shares.NewShareDeps()))),
		),
		Shares:         sharewire.New(shares.List, shares.Get, shares.Remove, shares.Stop),
		ReceivedShares: sharewire.NewReceivedShares(receive.NewListReceivedShares(deps.ReceivedShares.NewReceiveDeps()), deps.Catalogs.NewLeave(), deps.Choose),
		Subscription:   subscriptionwire.New(deps.Subscription.Identity, deps.Subscription.NewReadSubscription()),
		Identity:       identitywire.New(deps.Subscription.NewGetOrCreate()),
	}
}

// WithDeletions gives the backend the answer to the pause before many removals.
func (b *Backend) WithDeletions(pending ports.PausedStore, resolve *deletions.ResolveDeletions) *Backend {
	b.listing.Pending = pending
	b.Vaults.SetList(listvaults.NewListVaults(b.listing))
	b.Vaults.SetResolver(resolve)
	return b
}

// WithTransfers gives the backend the unfinished downloads and uploads of the vaults, which the list reads.
func (b *Backend) WithTransfers(downloads ports.DownloadEntries, uploads ports.UploadEntries) *Backend {
	b.listing.Downloads, b.listing.Uploads = downloads, uploads
	b.Vaults.SetList(listvaults.NewListVaults(b.listing))
	return b
}

// WithFailures gives the backend the failures of the last passes, which the list reads.
func (b *Backend) WithFailures(failures listvaults.Failures) *Backend {
	b.listing.Failures = failures
	b.Vaults.SetList(listvaults.NewListVaults(b.listing))
	return b
}

// WithUnsent sets the check of unsent changes that the disconnection of a vault runs before its files are deleted.
func (b *Backend) WithUnsent(unsent unlink.UnsentChanges) *Backend {
	b.Vaults.SetDisconnect(b.catalogs.NewDisconnect(unsent))
	return b
}
