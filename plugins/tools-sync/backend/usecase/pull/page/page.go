// Package page reads the pages of revisions of a remote vault and compares the state of the server with the state
// this device knows.
package page

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Reader reads the pages of one pull.
type Reader struct {
	revisions ports.RevisionReader
	format    note.RevisionFormat
	links     ports.Links
	vault     domain.VaultID
	remote    []byte
	link      *vaultlink.Link
	progress  *restore.Progress
}

// Parts are the pieces of one pull a reader works with.
type Parts struct {
	Vault    domain.VaultID
	Remote   []byte
	Link     *vaultlink.Link
	Progress *restore.Progress
}

// New returns the reader of the pages of one pull.
func New(revisions ports.RevisionReader, format note.RevisionFormat, links ports.Links, parts Parts) *Reader {
	return &Reader{
		revisions: revisions, format: format, links: links, vault: parts.Vault, remote: parts.Remote, link: parts.Link, progress: parts.Progress,
	}
}

// Fetch reads the page after since and records the verdict of the server. While the server is in the state this
// device knows, it raises the highest position seen.
func (r *Reader) Fetch(ctx context.Context, since uint64) (note.RevisionPage, error) {
	page, err := r.revisions.GetPage(ctx, r.remote, since, 0)
	if err != nil {
		return note.RevisionPage{}, err
	}
	verdict := restore.GetVerdict(
		restore.Memory{EpochID: r.link.RestoreEpochID, Cursor: r.link.ServerSeq, HighSeq: r.link.HighSeq, PinnedKey: nil},
		restore.Look{EpochID: page.RestoreEpochID, HeadSeq: page.HeadSeq, SignKey: nil},
	)
	r.progress.SetVerdict(page.RestoreEpochID, verdict)
	if !r.progress.IsSame() {
		return page, nil
	}
	return page, r.raiseHighSeq(ctx, page.HeadSeq)
}

func (r *Reader) raiseHighSeq(ctx context.Context, head uint64) error {
	if head <= r.link.HighSeq {
		return nil
	}
	r.link.HighSeq = head
	return r.links.UpdateLink(ctx, r.vault, func(fresh *vaultlink.Link) error {
		fresh.HighSeq = max(fresh.HighSeq, head)
		return nil
	})
}

// CheckNext checks the page before the pull reads the one after it.
func (r *Reader) CheckNext(pages int, since uint64, page note.RevisionPage) error {
	return r.format.CheckPage(pages, since, page.NextSeq, page.HasMore)
}
