// Package groups holds the dependencies of the backend, one group for each family of use cases that consume them,
// and builds the dependencies of those use cases from them.
package groups

import (
	"io"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog/cataloglog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/restore/serverheads"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/revokebounds"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/unlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/vaultstatus"
)

// State is the links and the records this device keeps of the vaults.
type State interface {
	ports.Links
	ports.Records
}

// Catalogs is what the use cases of the catalog of the synced vaults and of their removal from this device work with.
type Catalogs struct {
	Log        cataloglog.Deps
	Host       ports.Host
	Links      ports.Links
	Cloud      ports.CloudVaults
	Challenges ports.DeleteChallenges
	Forget     ports.Forgetter
	Health     ports.Health
	Random     io.Reader
	Locker     ports.VaultLocker
	Vaults     unlink.VaultList
	Errors     unlink.VaultErrors
}

// NewCatalogDeps returns the dependencies of the use cases of the catalog.
func (g Catalogs) NewCatalogDeps() catalog.Deps {
	return catalog.Deps{
		Log: cataloglog.NewLog(g.Log), Crypto: g.Log.Crypto, Identity: g.Log.Identity, Host: g.Host, State: g.Links, Cloud: g.Cloud,
		Challenges: g.Challenges, Forget: g.Forget, Health: g.Health, Random: g.Random, Locker: g.Locker,
	}
}

// NewConnectionUses returns the listing of the cloud vaults, the connection of a vault and its preview over heads.
func (g Catalogs) NewConnectionUses(heads preview.Heads) (*catalog.ListRemoteVaults, *catalog.ConnectVault, *preview.PreviewConnect) {
	deps := g.NewCatalogDeps()
	return catalog.NewListRemoteVaults(deps), catalog.NewConnectVault(deps), preview.NewPreviewConnect(preview.Deps{Heads: heads, Host: g.Host})
}

// NewRemovalUses returns what the vault list stops syncing a vault with; deleting the cloud copy first closes every
// open share of the vault through shares.
func (g Catalogs) NewRemovalUses(shares catalog.ShareCloser) (*unlink.StopSync, *catalog.DeleteCloudVault) {
	deleting := catalog.NewDeleteCloudVault(g.NewCatalogDeps(), shares)
	return unlink.NewStopSync(unlink.Deps{Links: g.Links, Forget: g.Forget, Vaults: g.Vaults, Cloud: deleting, Locker: g.Locker, Errors: g.Errors}), deleting
}

// NewDisconnect returns the use case that ends the sync of a vault whose changes all reached the server, as unsent reports.
func (g Catalogs) NewDisconnect(unsent unlink.UnsentChanges) *unlink.Disconnect {
	return unlink.NewDisconnect(unlink.DisconnectDeps{Links: g.Links, Forget: g.Forget, Locker: g.Locker, Unsent: unsent, Errors: g.Errors})
}

// NewLeave returns the use case that leaves a vault shared with this account.
func (g Catalogs) NewLeave() *unlink.Leave {
	return unlink.NewLeave(unlink.Deps{Links: g.Links, Forget: g.Forget, Vaults: g.Vaults, Cloud: nil, Locker: g.Locker, Errors: g.Errors})
}

// VaultList is what the list of the vaults of this device and their status work with.
type VaultList struct {
	Host         ports.Host
	State        State
	Statuses     ports.Statuses
	Crypto       ports.Crypto
	Identity     ports.Identity
	Choice       vaultstatus.Choice
	Contact      vaultstatus.Contact
	Errors       vaultstatus.Errors
	Subscription vaultstatus.SubscriptionChanges
	Transfers    ports.TransferProgress
}

// NewListing returns the dependencies of the list of the vaults, with no pause, no transfers and no failures.
func (g VaultList) NewListing() listvaults.Deps {
	return listvaults.Deps{
		Status: g.newStatus(), Host: g.Host, Links: g.State, Records: g.State, Statuses: g.Statuses, Crypto: g.Crypto,
		Pending: nil, Downloads: nil, Uploads: nil, Transfers: g.Transfers, Failures: nil,
	}
}

// NewVaultListUses returns what the vault list of the backend reads: each vault with its link and pause, and the state
// of the sync on this device.
func (g VaultList) NewVaultListUses(listing listvaults.Deps) (*listvaults.ListVaults, *vaultstatus.GetStatus) {
	return listvaults.NewListVaults(listing), g.newStatus()
}

func (g VaultList) newStatus() *vaultstatus.GetStatus {
	return vaultstatus.NewGetStatus(vaultstatus.Deps{
		Identity: g.Identity, Choice: g.Choice, Contact: g.Contact, Errors: g.Errors, Subscription: g.Subscription,
	})
}

// Keys is what the use cases of the keys of the vaults under the epochs of the account work with: their rotation, their
// endorsement under the newest key, the boundaries of a revoke and the heads of the vaults.
type Keys struct {
	Catalog        ports.CatalogAccess
	CatalogFormat  vaultlink.CatalogFormat
	Bodies         ports.CatalogBodies
	Chain          ports.Chain
	Crypto         ports.Crypto
	Identity       ports.Identity
	Host           ports.Host
	Links          ports.Links
	Random         io.Reader
	Revisions      ports.RevisionHistory
	RevisionFormat note.RevisionFormat
	Metas          ports.Metas
	Shares         ports.ShareOwner
	ShareFormat    domainshare.LogFormat
	Core           rotatevaultkeys.ChainAdopter
}

// NewRotateDeps returns the dependencies of the rotation of the vault keys.
func (g Keys) NewRotateDeps() rotatevaultkeys.Deps {
	return rotatevaultkeys.Deps{
		Catalog: g.Catalog, Format: g.CatalogFormat, Bodies: g.Bodies, Chain: g.Chain, Crypto: g.Crypto, Identity: g.Identity, Host: g.Host,
		State: g.Links, Random: g.Random, Core: g.Core,
	}
}

// NewEndorseDeps returns the dependencies of the endorsement of the vaults under the newest key, which reads the shares
// of a vault with shares.
func (g Keys) NewEndorseDeps(shares endorse.Shares) endorse.Deps {
	return endorse.Deps{
		Identity: g.Identity, Catalog: g.Catalog, CatalogFormat: g.CatalogFormat, Bodies: g.Bodies, Chain: g.Chain, Crypto: g.Crypto, Shares: shares,
		Rotation:  rotatevaultkeys.NewRotateVaultKeys(g.NewRotateDeps()),
		Revisions: g.Revisions, Format: g.RevisionFormat, Metas: g.Metas, Random: g.Random,
	}
}

// NewReadBoundaries returns the use case that reads the boundaries of a revoke.
func (g Keys) NewReadBoundaries() *revokebounds.ReadBoundaries {
	return revokebounds.NewReadBoundaries(revokebounds.Deps{
		Catalog: g.Catalog, CatalogFormat: g.CatalogFormat, Shares: g.Shares, ShareFormat: g.ShareFormat, Identity: g.Identity, Chain: g.Chain,
	})
}

// NewListVaultHeads returns the use case that lists the heads of the vaults on the server.
func (g Keys) NewListVaultHeads() *serverheads.ListVaultHeads {
	return serverheads.NewListVaultHeads(serverheads.Deps{Identity: g.Identity, Chain: g.Chain, Revisions: g.Revisions, RevisionFormat: g.RevisionFormat, Metas: g.Metas})
}
