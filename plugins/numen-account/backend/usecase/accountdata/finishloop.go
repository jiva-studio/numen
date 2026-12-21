package accountdata

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

// finishRetry is the wait between two looks for a deletion without an answer.
const finishRetry = time.Minute

// FinishLoop finishes a deletion of the cloud data that got no answer: it looks for one at the start of the session and
// then every minute.
type FinishLoop struct {
	finish *FinishCloudDeletion
	clock  ports.Clock
}

// NewFinishLoop returns the loop over the use case and the clock.
func NewFinishLoop(finish *FinishCloudDeletion, clock ports.Clock) *FinishLoop {
	return &FinishLoop{finish: finish, clock: clock}
}

// Execute runs until ctx ends and returns its error.
func (l *FinishLoop) Execute(ctx context.Context) error {
	for {
		if err := l.finish.Execute(ctx); ctx.Err() != nil {
			return errors.Join(ctx.Err(), err)
		}
		if err := l.clock.Wait(ctx, finishRetry); err != nil {
			return err
		}
	}
}
