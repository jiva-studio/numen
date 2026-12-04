package assembly

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokebounds"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog/cataloglog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/sharepull"
)

// NewCatalogDeps returns the dependencies of the use cases of the catalog over those of a pass.
func NewCatalogDeps(deps syncvault.Deps) catalog.Deps {
	return catalog.Deps{
		Log: cataloglog.Deps{Catalog: deps.CatalogAccess, Format: deps.CatalogFormat, Chain: deps.Chain, Crypto: deps.Crypto, Identity: deps.Identity, Journals: deps.Restore.Mirror},
		Host: deps.Host, State: deps.State, Cloud: deps.Cloud, Challenges: deps.Challenges, Forget: deps.Forget, Health: deps.Health,
		Random: deps.Random, Locker: deps.Locker,
	}
}

// NewListing returns the dependencies of the list of the vaults over those of a pass, with no pause and no transfers.
func NewListing(deps syncvault.Deps) listvaults.Deps {
	return listvaults.Deps{
		Host: deps.Host, Links: deps.State, Records: deps.State, Statuses: deps.Progress, Crypto: deps.Crypto, Locker: deps.Locker, Cloud: deps.Cloud,
		Pending: nil, Downloads: nil, Uploads: nil,
	}
}

// NewShareDeps returns the dependencies of the use cases of sharing over those of a pass.
func NewShareDeps(deps syncvault.Deps) share.Deps {
	return share.Deps{
		Shares: deps.Shares, ReaderChains: deps.ReaderChains, ShareFormat: deps.ShareFormat, Revisions: deps.Revisions, RevisionFormat: deps.RevisionFormat, Chain: deps.Chain, Crypto: deps.Crypto,
		Identity: deps.Identity, Links: deps.State, States: deps.ShareStates, OwnedShares: deps.OwnedShares, Health: deps.Health, Clock: deps.Clock, Random: deps.Random,
	}
}

// NewReceiveDeps returns the dependencies of the use cases of receiving over those of a pass.
func NewReceiveDeps(deps syncvault.Deps) receive.Deps {
	return receive.Deps{
		Pull: sharepull.Deps{
			Shares: deps.Shares, ShareFormat: deps.ShareFormat, RevisionFormat: deps.ShareRevisionFormat, Opener: deps.BlobDecoder, Crypto: deps.Crypto, Box: deps.Box,
			Identity: deps.Identity, Host: deps.Host, Notes: deps.Notes, Links: deps.State, Records: deps.State,
		},
		Statuses: deps.Progress, Vaults: deps.Vaults, Folders: deps.Folders, Clock: deps.Clock, Locker: deps.Locker,
	}
}

// NewReadBoundaries returns the use case that reads the boundaries of a revoke over the dependencies of a pass.
func NewReadBoundaries(deps syncvault.Deps) *revokebounds.ReadBoundaries {
	return revokebounds.NewReadBoundaries(revokebounds.Deps{
		Catalog: deps.CatalogAccess, CatalogFormat: deps.CatalogFormat, Shares: deps.Shares, ShareFormat: deps.ShareFormat, Identity: deps.Identity, Chain: deps.Chain,
	})
}

// NewEndorseDeps returns the dependencies of the endorsement of the vaults under the newest key over those of a pass.
func NewEndorseDeps(deps syncvault.Deps) endorse.Deps {
	return endorse.Deps{
		Identity: deps.Identity, Catalog: deps.CatalogAccess, CatalogFormat: deps.CatalogFormat, Chain: deps.Chain, Crypto: deps.Crypto,
		Shares: share.NewReadShares(NewShareDeps(deps)), Revisions: deps.Revisions, Format: deps.RevisionFormat, Random: deps.Random,
	}
}
