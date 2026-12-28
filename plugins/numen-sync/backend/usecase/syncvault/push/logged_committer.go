package push

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// LoggedCommitter commits files to the server and logs why the storage rejected one.
type LoggedCommitter struct {
	inner Committer
	warn  func(message string, err error)
}

// NewLoggedCommitter returns the committer over inner that logs with warn.
func NewLoggedCommitter(inner Committer, warn func(message string, err error)) *LoggedCommitter {
	return &LoggedCommitter{inner: inner, warn: warn}
}

// Execute commits the files and returns the answer of the server for each.
func (c *LoggedCommitter) Execute(ctx context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error) {
	outcomes, err := c.inner.Execute(ctx, in)
	for _, outcome := range outcomes {
		if outcome.Status == transfer.StorageRejected {
			c.warn("the storage rejected "+outcome.Path, outcome.Failure)
		}
	}
	return outcomes, err
}
