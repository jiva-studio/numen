// Package service is the composition root of Numen Sync: it builds the adapters and the use cases, keeps the sign-in
// and the sync running, and answers the methods of the settings view.
package service

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/accountdata"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/lifecycle"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listheads"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/accountwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/downloadwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/invitewire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/sharewire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/subscriptionwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/vaultwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/serverheads"
)

// Backend answers the methods of the settings view.
type Backend struct {
	life    *lifecycle.Lifecycle
	listing listvaults.Deps
	*vaultwire.Vaults
	*downloadwire.Downloads
	*sharewire.Shares
	*sharewire.ReceivedShares
	*invitewire.Invites
	*subscriptionwire.Subscription
	*subscriptionwire.Payments
	*accountwire.Account
}

// NewBackend returns the backend over the dependencies of a pass.
func NewBackend(deps syncvault.Deps) *Backend {
	heads := listheads.NewListHeads(listheads.Deps{
		Keys:  catalog.NewListVaultKeys(assembly.NewCatalogDeps(deps)),
		Heads: restore.NewListVaultHeads(serverheads.Deps{Identity: deps.Identity, Chain: deps.Chain, Revisions: deps.Revisions, RevisionFormat: deps.RevisionFormat}),
	})
	listing := assembly.NewListing(deps)
	return &Backend{
		life: nil, Downloads: nil, Invites: nil, listing: listing,
		Vaults: vaultwire.New(
			vaultwire.NewVaultList(assembly.NewVaultListUses(deps, listing)),
			vaultwire.NewConnections(assembly.NewConnectionUses(deps, heads)),
			vaultwire.NewRemovals(assembly.NewRemovalUses(deps)),
		),
		Shares:         sharewire.New(assembly.NewShareUses(deps)),
		ReceivedShares: sharewire.NewReceivedShares(assembly.NewReceivedUses(deps)),
		Subscription:   subscriptionwire.New(assembly.NewSubscriptionUses(deps)),
		Payments:       subscriptionwire.NewPayments(assembly.NewPaymentUses(deps)),
		Account:        accountwire.New(),
	}
}

// WithAccountData gives the backend the deletion, the restore and the export of the account.
func (b *Backend) WithAccountData(deps accountdata.Deps) *Backend {
	b.Use(assembly.NewAccountUses(deps))
	return b
}

// WithDeletions gives the backend the answer to the pause before many removals.
func (b *Backend) WithDeletions(pending ports.PausedStore, resolve *deletions.ResolveDeletions) *Backend {
	b.listing.Pending = pending
	b.SetList(listvaults.NewListVaults(b.listing))
	b.SetResolver(resolve)
	return b
}

// WithTransfers gives the backend the unfinished downloads and uploads of the vaults, which the list reads.
func (b *Backend) WithTransfers(downloads ports.DownloadEntries, uploads ports.UploadEntries) *Backend {
	b.listing.Downloads, b.listing.Uploads = downloads, uploads
	b.SetList(listvaults.NewListVaults(b.listing))
	return b
}

// WithDownloads gives the backend the methods of the downloads of absent files.
func (b *Backend) WithDownloads(downloads *downloadwire.Downloads) *Backend {
	b.Downloads = downloads
	return b
}

// WithInvites gives the backend the methods of sharing a folder by a link.
func (b *Backend) WithInvites(invites *invitewire.Invites) *Backend {
	b.Invites = invites
	return b
}
