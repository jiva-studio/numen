package assembly

import (
	"io"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokebounds"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/unlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/vaultstatus"
)

// State is the links and the records this device keeps of the vaults.
type State interface {
	ports.Links
	ports.Records
}

// Deps are what the use cases of the backend are built from, one group for each family of use cases that consume it.
type Deps struct {
	Catalogs  Catalogs
	Listing   Listing
	Keys      Keys
	Sharing   ShareSources
	Receiving Receiving
	Billing   Billing
	Recovery  Recovery
}

// Catalogs is what the use cases of the catalog of the synced vaults and of their removal from this device work with.
type Catalogs struct {
	Access     ports.CatalogAccess
	Format     vaultlink.CatalogFormat
	Chain      ports.Chain
	Crypto     ports.Crypto
	Identity   ports.Identity
	Host       ports.Host
	Links      ports.Links
	Journals   ports.Journals
	Cloud      ports.CloudVaults
	Challenges ports.DeleteChallenges
	Forget     ports.Forgetter
	Health     ports.Health
	Random     io.Reader
	Locker     ports.VaultLocker
	Vaults     ports.VaultList
}

// NewCatalogDeps returns the dependencies of the use cases of the catalog.
func (g Catalogs) NewCatalogDeps() catalog.Deps {
	return catalog.Deps{
		Catalog: g.Access, Format: g.Format, Chain: g.Chain, Crypto: g.Crypto, Identity: g.Identity, Host: g.Host, State: g.Links, Journals: g.Journals,
		Cloud: g.Cloud, Challenges: g.Challenges, Forget: g.Forget, Health: g.Health, Random: g.Random, Locker: g.Locker,
	}
}

// NewConnectionUses returns the listing of the cloud vaults, the connection of a vault and its preview over heads.
func (g Catalogs) NewConnectionUses(heads preview.Heads) (*catalog.ListRemoteVaults, *catalog.ConnectVault, *preview.PreviewConnect) {
	deps := g.NewCatalogDeps()
	return catalog.NewListRemoteVaults(deps), catalog.NewConnectVault(deps), preview.NewPreviewConnect(preview.Deps{Heads: heads, Host: g.Host})
}

// NewRemovalUses returns the stop of the sync of a vault and the deletion of a cloud vault, which closes its shares with shares.
func (g Catalogs) NewRemovalUses(shares catalog.ShareCloser) (*unlink.StopSync, *catalog.DeleteCloudVault) {
	deleting := catalog.NewDeleteCloudVault(g.NewCatalogDeps(), shares)
	return unlink.NewStopSync(unlink.Deps{Links: g.Links, Forget: g.Forget, Vaults: g.Vaults, Cloud: deleting, Locker: g.Locker}), deleting
}

// NewLeave returns the use case that leaves a vault shared with this account.
func (g Catalogs) NewLeave() *unlink.Leave {
	return unlink.NewLeave(unlink.Deps{Links: g.Links, Forget: g.Forget, Vaults: g.Vaults, Cloud: nil, Locker: g.Locker})
}

// Listing is what the list of the vaults of this device and their status work with.
type Listing struct {
	Host     ports.Host
	State    State
	Statuses ports.Statuses
	Crypto   ports.Crypto
	Locker   ports.VaultLocker
	Cloud    ports.CloudVaults
	Identity ports.Identity
	Chain    ports.Chain
}

// NewListing returns the dependencies of the list of the vaults, with no pause and no transfers.
func (g Listing) NewListing() listvaults.Deps {
	return listvaults.Deps{
		Host: g.Host, Links: g.State, Records: g.State, Statuses: g.Statuses, Crypto: g.Crypto, Locker: g.Locker, Cloud: g.Cloud,
		Pending: nil, Downloads: nil, Uploads: nil,
	}
}

// NewVaultListUses returns the list of the vaults over listing and the status of the sync.
func (g Listing) NewVaultListUses(listing listvaults.Deps) (*listvaults.ListVaults, *vaultstatus.GetStatus) {
	return listvaults.NewListVaults(listing), vaultstatus.NewGetStatus(vaultstatus.Deps{Identity: g.Identity, Chain: g.Chain, Host: g.Host, Statuses: g.Statuses})
}

// Keys is what the use cases of the keys of the vaults under the epochs of the account work with: their rotation, their
// endorsement under the newest key, the boundaries of a revoke and the heads of the vaults.
type Keys struct {
	Catalog        ports.CatalogAccess
	CatalogFormat  vaultlink.CatalogFormat
	Chain          ports.Chain
	Crypto         ports.Crypto
	Identity       ports.Identity
	Host           ports.Host
	Links          ports.Links
	Random         io.Reader
	Revisions      ports.RevisionHistory
	RevisionFormat note.RevisionFormat
	Shares         ports.ShareOwner
	ShareFormat    domainshare.LogFormat
}

// NewRotateDeps returns the dependencies of the rotation of the vault keys.
func (g Keys) NewRotateDeps() rotatevaultkeys.Deps {
	return rotatevaultkeys.Deps{
		Catalog: g.Catalog, Format: g.CatalogFormat, Chain: g.Chain, Crypto: g.Crypto, Identity: g.Identity, Host: g.Host, State: g.Links, Random: g.Random,
	}
}

// NewEndorseDeps returns the dependencies of the endorsement of the vaults under the newest key, which reads the shares
// of a vault with shares.
func (g Keys) NewEndorseDeps(shares endorse.Shares) endorse.Deps {
	return endorse.Deps{
		Identity: g.Identity, Catalog: g.Catalog, CatalogFormat: g.CatalogFormat, Chain: g.Chain, Crypto: g.Crypto, Shares: shares, Revisions: g.Revisions,
		Format: g.RevisionFormat, Random: g.Random,
	}
}

// NewReadBoundaries returns the use case that reads the boundaries of a revoke.
func (g Keys) NewReadBoundaries() *revokebounds.ReadBoundaries {
	return revokebounds.NewReadBoundaries(revokebounds.Deps{
		Catalog: g.Catalog, CatalogFormat: g.CatalogFormat, Shares: g.Shares, ShareFormat: g.ShareFormat, Identity: g.Identity, Chain: g.Chain,
	})
}

// NewListVaultHeads returns the use case that lists the heads of the vaults on the server.
func (g Keys) NewListVaultHeads() *restore.ListVaultHeads {
	return restore.NewListVaultHeads(restore.HeadDeps{Identity: g.Identity, Chain: g.Chain, Revisions: g.Revisions, RevisionFormat: g.RevisionFormat})
}
