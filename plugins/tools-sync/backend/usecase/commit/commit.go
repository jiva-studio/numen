// Package commit seals the files that changed on this device and commits them to the server as signed
// revisions: whole files, files that moved and files that were removed.
package commit

import (
	"context"
	"errors"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Uploader sends a file too big to read whole.
type Uploader interface {
	Execute(ctx context.Context, in transfer.UploadInput) (transfer.UploadResult, error)
	FindNewFileID(ctx context.Context, vault domain.VaultID, path string) ([]byte, error)
	Forget(ctx context.Context, vault domain.VaultID, fileID []byte) error
	Drop(ctx context.Context, vault domain.VaultID, remote, fileID []byte) error
}

// Deps are what the use case needs. Sent, which counts the bytes sent for the progress of the vault, may be nil.
type Deps struct {
	Sealer    ports.BlobSealer
	Revisions ports.RevisionWriter
	Format    note.RevisionFormat
	Blobs     ports.BlobUploader
	Identity  ports.Identity
	Crypto    ports.Crypto
	Metas     ports.Metas
	Uploads   Uploader
	Random    io.Reader
	Clock     ports.Clock
	Sent      ports.SendProgress
}

func (d Deps) signRevision(ctx context.Context, revision *note.Revision) error {
	signature, err := d.Identity.SignAsDevice(ctx, d.Format.GetRevisionMessage(revision))
	revision.Signature = signature
	return err
}

// CommitRevisions commits files in batches of note.BatchFiles; a file too big to read whole goes alone.
type CommitRevisions struct{ deps Deps }

// NewCommitRevisions returns the use case over the dependencies.
func NewCommitRevisions(deps Deps) *CommitRevisions { return &CommitRevisions{deps: deps} }

// Execute returns one outcome for each file, in the order of the input. A note under a folder of shares is sealed under
// the key of that share. On an error it returns, with the error, the outcomes of the
// batches the server committed before it.
func (u *CommitRevisions) Execute(ctx context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error) {
	author, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	run := &batchRun{deps: u.deps, in: in, author: author.DeviceSignKey}
	outcomes := make([]ports.CommitOutcome, 0, len(in.Files))
	for _, batch := range transfer.SplitBatches(in.Files, note.BatchFiles) {
		if transfer.IsBig(batch) {
			outcome, err := run.executeBig(ctx, in.VaultID, batch[0])
			if err != nil {
				return outcomes, err
			}
			outcomes = append(outcomes, outcome)
			continue
		}
		committed, err := run.execute(ctx, batch)
		if err != nil {
			return outcomes, err
		}
		outcomes = append(outcomes, committed...)
	}
	return outcomes, nil
}

var (
	errUnexpectedAnswer = errors.New("the server answered a batch it did not commit with no conflict")
	errNoShareKey       = errors.New("the share has no key for its epoch")
)
