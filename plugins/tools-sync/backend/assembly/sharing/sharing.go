// Package sharing is what the use cases of sharing a folder and receiving a share reach: the logs and the reader
// chains of the shares on the server, their formats, and what this device keeps of the shares it owns and receives.
package sharing

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are the parts the use cases of the shares call.
type Deps struct {
	Shares         ports.Shares
	ReaderChains   ports.ReaderChains
	Format         share.LogFormat
	RevisionFormat note.ShareRevisionFormat
	States         ports.ShareStates
	Owned          ports.OwnedShares
	Box            ports.Box
	Folders        ports.Folders
}
