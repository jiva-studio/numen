package accountdata

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// finishRetry is the wait before a deletion without an answer is asked again.
const finishRetry = time.Minute

// FinishLoop finishes, from the start of the session, a deletion of the cloud data that got no answer before, and asks
// again after each minute the server does not answer.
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
	for isUnanswered(l.finish.Execute(ctx)) {
		if err := l.clock.Wait(ctx, finishRetry); err != nil {
			return err
		}
	}
	<-ctx.Done()
	return ctx.Err()
}
