package assembly

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share/readshares"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share/rewrap"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share/sharelog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
)

// ShareSources are the stores, servers and sources the parts of sharing read and write through.
type ShareSources struct {
	Read           readshares.Deps
	ReaderChains   ports.ReaderChains
	Revisions      ports.RevisionHistory
	RevisionFormat note.RevisionFormat
	Chain          ports.Chain
	Health         ports.Health
	Clock          ports.Clock
}

// NewSharing returns the dependencies of the use cases of sharing: the reader of the shares, the writer of their logs,
// the rotation of their keys and the rewrap of their files, over the sources.
func NewSharing(sources ShareSources) share.Deps {
	read := sources.Read
	reader := readshares.NewReadShares(read)
	rotation := sharelog.NewRotation(read.Random, sources.ReaderChains, sources.Health)
	writer := sharelog.NewWriter(sharelog.Deps{
		Reader: reader, Rotation: rotation, Shares: read.Shares, Format: read.ShareFormat, Crypto: read.Crypto, Identity: read.Identity, Links: read.Links,
		Clock: sources.Clock, Random: read.Random,
	})
	rewrapping := rewrap.NewRewrap(rewrap.Deps{
		Links: read.Links, Crypto: read.Crypto, Identity: read.Identity, Chain: sources.Chain, Revisions: sources.Revisions, RevisionFormat: sources.RevisionFormat,
		Random: read.Random,
	})
	return share.Deps{
		Reader: reader, Writer: writer, Rotation: rotation, Rewrap: rewrapping, Format: read.ShareFormat, States: read.States, Identity: read.Identity,
		Random: read.Random,
	}
}

// NewShareDeps returns the dependencies of the use cases of sharing over those of a pass.
func NewShareDeps(deps syncvault.Deps) share.Deps {
	return NewSharing(ShareSources{
		Read: newReadSharesDeps(deps), ReaderChains: deps.ReaderChains, Revisions: deps.Revisions, RevisionFormat: deps.RevisionFormat, Chain: deps.Chain,
		Health: deps.Health, Clock: deps.Clock,
	})
}

// NewReadShares returns the use case that reads the shares of a vault over the dependencies of a pass.
func NewReadShares(deps syncvault.Deps) *readshares.ReadShares {
	return readshares.NewReadShares(newReadSharesDeps(deps))
}

func newReadSharesDeps(deps syncvault.Deps) readshares.Deps {
	return readshares.Deps{
		Shares: deps.Shares, OwnedShares: deps.OwnedShares, ShareFormat: deps.ShareFormat, Crypto: deps.Crypto, Identity: deps.Identity, Links: deps.State,
		States: deps.ShareStates, Random: deps.Random,
	}
}
