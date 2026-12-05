package groups

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/localfiles"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/resend"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/serverheads"
)

// Recovery is what the recovery after a restored server works with: the epoch of the server, the pinned key, the copies
// of the logs and the files it could not bring back, and what it reads and writes again.
type Recovery struct {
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
	Metas          ports.Metas
	Crypto         ports.Crypto
	Host           ports.Host
	State          State
	Clock          ports.Clock
}

// NewRecoverAccount returns the recovery of the account: the check of the epoch and the replay of the catalog.
func (g Recovery) NewRecoverAccount() *restore.RecoverAccount {
	return restore.NewRecoverAccount(restore.AccountDeps{
		Epochs: g.Epochs, Mirror: g.Mirror, Catalog: g.Catalog, CatalogFormat: g.CatalogFormat, Chain: g.Chain, Identity: g.Identity,
	})
}

// NewVaultDeps returns the dependencies of the recovery of a vault, which commits files again with commit and remove
// and reads the shares of a vault with shares.
func (g Recovery) NewVaultDeps(commit resend.Committer, remove resend.Remover, shares restore.SharesReader) restore.VaultDeps {
	return restore.VaultDeps{
		Heads: serverheads.NewReader(serverheads.Deps{Identity: g.Identity, Chain: g.Chain, Revisions: g.Revisions, RevisionFormat: g.RevisionFormat, Metas: g.Metas}),
		Files: localfiles.NewReader(g.Host), Send: resend.NewSender(resend.Deps{Commit: commit, Remove: remove, Records: g.State, Clock: g.Clock}),
		Epochs: g.Epochs, Blobs: g.BlobLocations, Crypto: g.Crypto, State: g.State, Clock: g.Clock, Unrestored: g.Unrestored, Shares: shares,
	}
}
