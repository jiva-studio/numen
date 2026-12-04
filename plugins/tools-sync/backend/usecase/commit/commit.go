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
}

// Deps are what the use case needs.
type Deps struct {
	Sealer    ports.BlobSealer
	Revisions ports.RevisionWriter
	Format    note.RevisionFormat
	Blobs     ports.BlobUploader
	Identity  ports.Identity
	Crypto    ports.Crypto
	Uploads   Uploader
	Random    io.Reader
	Clock     ports.Clock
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
// the key of that share.
func (u *CommitRevisions) Execute(ctx context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error) {
	author, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	run := &batchRun{deps: u.deps, vault: in.Vault, author: author.DeviceSignKey, shares: in.Shares}
	outcomes := make([]ports.CommitOutcome, 0, len(in.Files))
	for _, group := range groupFiles(in.Files) {
		if group[0].Stat == nil {
			done, err := run.execute(ctx, group)
			if err != nil {
				return nil, err
			}
			outcomes = append(outcomes, done...)
			continue
		}
		outcome, err := run.executeBig(ctx, in.VaultID, group[0])
		if err != nil {
			return nil, err
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes, nil
}

// groupFiles splits the files, in order, into batches of at most note.BatchFiles files read whole, each file too big to
// read whole on its own.
func groupFiles(files []transfer.File) [][]transfer.File {
	var groups [][]transfer.File
	var small []transfer.File
	for _, file := range files {
		if file.Stat != nil {
			if len(small) > 0 {
				groups, small = append(groups, small), nil
			}
			groups = append(groups, []transfer.File{file})
			continue
		}
		if small = append(small, file); len(small) == note.BatchFiles {
			groups, small = append(groups, small), nil
		}
	}
	if len(small) > 0 {
		groups = append(groups, small)
	}
	return groups
}

var (
	errUnexpectedAnswer = errors.New("the server answered a batch it did not commit with no conflict")
	errNoShareKey       = errors.New("the share has no key for its epoch")
)
