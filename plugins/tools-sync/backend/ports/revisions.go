package ports

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
)

// RevisionReader reads changes of a remote vault.
type RevisionReader interface {
	GetPage(ctx context.Context, vaultID []byte, since uint64, limit uint32) (note.RevisionPage, error)
}

// RevisionWriter commits revisions of a remote vault.
type RevisionWriter interface {
	Commit(ctx context.Context, vaultID []byte, revisions []*note.Revision) (note.CommitResult, error)
}

// RevisionHistory reads and commits revisions of a remote vault.
type RevisionHistory interface {
	RevisionReader
	RevisionWriter
}
