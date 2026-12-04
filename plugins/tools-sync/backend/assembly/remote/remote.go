// Package remote is what the use cases of the backend reach on the sync server: the catalog of the vaults, the chain
// of the account, the revisions of the notes and the subscription, with the formats they are written in.
package remote

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are the parts of the server the use cases call.
type Deps struct {
	CatalogAccess  ports.CatalogAccess
	CatalogFormat  vaultlink.CatalogFormat
	Cloud          ports.CloudVaults
	Challenges     ports.DeleteChallenges
	Chain          ports.Chain
	Revisions      ports.RevisionHistory
	RevisionFormat note.RevisionFormat
	BlobDecoder    ports.BlobDecoder
	Subscriptions  ports.Subscriptions
	Shop           ports.Shop
}
