package transcribe

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Runs claims the recording of a run and ends the claim.
type Runs interface {
	// Claim claims the recording of the vault for one run and returns its key, or false when a run holds it
	// or the runs are closed. A claimed run ends with EndRun.
	Claim(vault domain.VaultID, path string) (string, bool)
	// Release lets another run claim the recording of the key.
	Release(key string)
	// EndRun ends a run that Claim started.
	EndRun()
	IsRunning(vault domain.VaultID, path string) bool
	IsClosed() bool
}

// Shutdown ends the runs under way.
type Shutdown interface {
	// Close refuses every later claim, cancels the contexts of CancelOnClose and waits for every claimed run
	// to end.
	Close()
	// Wait waits until every claimed run has ended.
	Wait()
	// CancelOnClose derives from ctx a context that Close also cancels.
	CancelOnClose(ctx context.Context) (context.Context, context.CancelFunc)
}

// Marks tells the work the plugin started on its own from the work people asked for.
type Marks interface {
	// MarkBackground marks the task as work the plugin started on its own, or clears the mark of a person's
	// request, and returns the function that clears the mark it set.
	MarkBackground(taskID string, isBackground bool) func()
	IsBackground(taskID string) bool
}

// ContentLocks lets one run at a time write the transcript of a recording.
type ContentLocks interface {
	// LockContent waits until no other run writes the transcript of the key in the vault and returns the
	// function that unlocks it. notifyWaiting is called each time the lock is found held.
	LockContent(ctx context.Context, vault domain.VaultID, key string, notifyWaiting func()) (func(), error)
}

// RunSet is the runs of the plugin as the transcriber and the transcriptions use them.
type RunSet struct {
	Runs     Runs
	Shutdown Shutdown
	Marks    Marks
	Locks    ContentLocks
}
