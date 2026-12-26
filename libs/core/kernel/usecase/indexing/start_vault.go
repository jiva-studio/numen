package indexing

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// StartedVault is the passes behind one vault. Publish makes the refresh of this run the one a saved note goes
// through, and Retire ends that. UnwatchedFolders yields why folders of a followed vault have no watch.
type StartedVault struct {
	Read             func(ctx context.Context, during func()) (vaultreading.ScanResult, error)
	Run              func(ctx context.Context)
	Unwatched        error
	UnwatchedFolders <-chan error
	Publish          func()
	Retire           func()
}

// StartVault opens a vault for a window, each time through an opener of its own.
type StartVault struct {
	createOpener func() *VaultOpener
	current      *CurrentRefresh
}

// NewStartVault returns the use case over the openers it creates and the refresh a saved note goes through.
func NewStartVault(createOpener func() *VaultOpener, current *CurrentRefresh) *StartVault {
	return &StartVault{createOpener: createOpener, current: current}
}

// Execute starts the watch of v and returns the walk beside it. rebuild indexes every file again instead of
// trusting the index. changed receives what the watch collects and errorHandler the errors it meets.
func (u *StartVault) Execute(
	ctx context.Context, v domain.Vault, rebuild bool, changed func(VaultChanges), errorHandler window.ErrorHandler,
) StartedVault {
	opening := u.createOpener()
	opening.ShouldRebuild = rebuild
	open := opening.Begin(ctx, v, changed, errorHandler)
	refresh := opening.GetRefresh()
	return StartedVault{
		Read:             open.Read,
		Run:              open.Run,
		Unwatched:        open.GetUnwatchedReason(),
		UnwatchedFolders: open.GetUnwatchedFolders(),
		Publish:          func() { u.current.Publish(refresh) },
		Retire:           u.current.Retire,
	}
}
