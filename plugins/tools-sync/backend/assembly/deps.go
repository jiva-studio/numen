package assembly

import (
	"io"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/recovery"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/remote"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/sharing"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokebounds"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/rotatevaultkeys"
)

// State is the links and the records this device keeps of the vaults.
type State interface {
	ports.Links
	ports.Records
}

// Progress is how the last pass over each vault ended and the notes it saw.
type Progress interface {
	ports.Statuses
	ports.Sightings
}

// Deps are what the use cases of the backend are built from: the parts of this device, the server, the shares and
// the recovery after a restored server.
type Deps struct {
	Crypto   ports.Crypto
	Identity ports.Identity
	Host     ports.Host
	Notes    ports.NoteHost
	Vaults   ports.VaultList
	State    State
	Progress Progress
	Forget   ports.Forgetter
	Locker   ports.VaultLocker
	Health   ports.Health
	Clock    ports.Clock
	Random   io.Reader
	Remote   remote.Deps
	Sharing  sharing.Deps
	Restore  recovery.Deps
}
// NewCatalogDeps returns the dependencies of the use cases of the catalog.
func NewCatalogDeps(deps Deps) catalog.Deps {
	return catalog.Deps{
		Catalog: deps.Remote.CatalogAccess, Format: deps.Remote.CatalogFormat, Chain: deps.Remote.Chain, Crypto: deps.Crypto, Identity: deps.Identity, Host: deps.Host, State: deps.State,
		Journals: deps.Restore.Mirror, Cloud: deps.Remote.Cloud, Challenges: deps.Remote.Challenges, Forget: deps.Forget, Health: deps.Health,
		Random: deps.Random, Locker: deps.Locker,
	}
}

// NewListing returns the dependencies of the list of the vaults, with no pause and no transfers.
func NewListing(deps Deps) listvaults.Deps {
	return listvaults.Deps{
		Host: deps.Host, Links: deps.State, Records: deps.State, Statuses: deps.Progress, Crypto: deps.Crypto, Locker: deps.Locker, Cloud: deps.Remote.Cloud,
		Pending: nil, Downloads: nil, Uploads: nil,
	}
}

// NewReceiveDeps returns the dependencies of the use cases of receiving.
func NewReceiveDeps(deps Deps) receive.Deps {
	return receive.Deps{
		Shares: deps.Sharing.Shares, ShareFormat: deps.Sharing.Format, RevisionFormat: deps.Sharing.RevisionFormat, Opener: deps.Remote.BlobDecoder, Crypto: deps.Crypto, Box: deps.Sharing.Box, Identity: deps.Identity, Host: deps.Host,
		Notes: deps.Notes, Links: deps.State, Records: deps.State, Statuses: deps.Progress, Vaults: deps.Vaults, Folders: deps.Sharing.Folders, Clock: deps.Clock, Locker: deps.Locker,
	}
}

// NewReadBoundaries returns the use case that reads the boundaries of a revoke.
func NewReadBoundaries(deps Deps) *revokebounds.ReadBoundaries {
	return revokebounds.NewReadBoundaries(revokebounds.Deps{
		Catalog: deps.Remote.CatalogAccess, CatalogFormat: deps.Remote.CatalogFormat, Shares: deps.Sharing.Shares, ShareFormat: deps.Sharing.Format, Identity: deps.Identity, Chain: deps.Remote.Chain,
	})
}

// NewEndorseDeps returns the dependencies of the endorsement of the vaults under the newest key.
func NewEndorseDeps(deps Deps) endorse.Deps {
	return endorse.Deps{
		Identity: deps.Identity, Catalog: deps.Remote.CatalogAccess, CatalogFormat: deps.Remote.CatalogFormat, Chain: deps.Remote.Chain, Crypto: deps.Crypto,
		Shares: NewReadShares(deps), Revisions: deps.Remote.Revisions, Format: deps.Remote.RevisionFormat, Random: deps.Random,
	}
}

// NewRotateDeps returns the dependencies of the rotation of the vault keys.
func NewRotateDeps(deps Deps) rotatevaultkeys.Deps {
	return rotatevaultkeys.Deps{
		Catalog: deps.Remote.CatalogAccess, Format: deps.Remote.CatalogFormat, Chain: deps.Remote.Chain, Crypto: deps.Crypto, Identity: deps.Identity, Host: deps.Host, State: deps.State, Random: deps.Random,
	}
}
