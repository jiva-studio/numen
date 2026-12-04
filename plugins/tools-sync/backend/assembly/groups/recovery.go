package groups

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
)

// Recovery is what the recovery after a restored server works with: the epoch of the server, the pinned key, the copies
// of the logs and the files it could not bring back, and what it reads and writes again. Address is the address of the
// server, the name its key is pinned under.
type Recovery struct {
	Address        string
	Epochs         ports.Epochs
	Mirror         ports.Mirror
	Catalog        ports.CatalogReplay
	CatalogFormat  vaultlink.CatalogFormat
	BlobLocations  ports.BlobLocations
	Unrestored     ports.UnrestoredFiles
	Chain          ports.Chain
	Identity       ports.Identity
	Revisions      ports.RevisionReader
	RevisionFormat note.RevisionFormat
	Crypto         ports.Crypto
	Host           ports.Host
	State          State
	Clock          ports.Clock
}

// NewRecoveryDeps returns the dependencies of the recovery, which commits files again with commit and remove and reads
// the shares of a vault with shares.
func (g Recovery) NewRecoveryDeps(commit restore.Committer, remove restore.Remover, shares restore.SharesReader) restore.Deps {
	return restore.Deps{
		Address: g.Address, Epochs: g.Epochs, Mirror: g.Mirror, Catalog: g.Catalog, CatalogFormat: g.CatalogFormat, Chain: g.Chain, Identity: g.Identity,
		Revisions: g.Revisions, RevisionFormat: g.RevisionFormat, Blobs: g.BlobLocations, Crypto: g.Crypto, Host: g.Host, State: g.State, Commit: commit,
		Remove: remove, Clock: g.Clock, Unrestored: g.Unrestored, Shares: shares,
	}
}
