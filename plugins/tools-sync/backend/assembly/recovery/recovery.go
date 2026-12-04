// Package recovery is where the recovery after a restored server reads the epoch and keeps the pinned key, the copies
// of the logs and the files it could not bring back.
package recovery

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are the parts the recovery calls. Address is the address of the server, the name its key is pinned under.
type Deps struct {
	Address       string
	Epochs        ports.Epochs
	Catalog       ports.CatalogReplay
	CatalogFormat vaultlink.CatalogFormat
	BlobLocations ports.BlobLocations
	Mirror        ports.Mirror
	Unrestored    ports.UnrestoredFiles
}
