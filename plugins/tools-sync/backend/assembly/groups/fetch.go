package groups

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile/fill"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile/head"
)

// Fetch is what the download of an absent file works with: the stager of big files, the revisions and blobs of the
// server, and the vault the file is filled in.
type Fetch struct {
	Stage     fill.Stager
	Revisions ports.RevisionReader
	Format    note.RevisionFormat
	Openers   ports.Openers
	Blobs     ports.BlobReader
	Crypto    ports.Crypto
	Host      ports.Host
	State     fill.State
	Shares    head.SharesReader
	Identity  ports.Identity
	Chain     ports.Chain
}

// NewFetchFile returns the use case that downloads absent files.
func (g Fetch) NewFetchFile() *fetchfile.FetchFile {
	read := head.NewReadHead(head.Deps{Revisions: g.Revisions, Format: g.Format, Metas: g.Openers.Metas, Shares: g.Shares, Identity: g.Identity, Chain: g.Chain})
	return fetchfile.NewFetchFile(fetchfile.Deps{
		Fill: fill.NewFill(fill.Deps{Stage: g.Stage, Opener: g.Openers.Blobs, Blobs: g.Blobs, Crypto: g.Crypto, Host: g.Host, State: g.State, Head: read}),
	})
}
