package feed

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Automatic transcribes the recordings the file change feed of a vault names while it is on: on each onFilesChanged
// event of the vault, and over the shown vault when it is turned on.
type Automatic struct {
	follower      *Follower
	getShownVault func(ctx context.Context) (domain.VaultID, error)
	report        func(what string, err error)
	isOn          atomic.Bool
	closing       chan struct{}
	wg            sync.WaitGroup
}

// NewAutomatic returns the automatic runs of the follower, over the vault shown reads when they are turned on. report receives the failures of the background work.
func NewAutomatic(
	follower *Follower, shown func(ctx context.Context) (domain.VaultID, error), report func(what string, err error),
) *Automatic {
	return &Automatic{follower: follower, getShownVault: shown, report: report, isOn: atomic.Bool{}, closing: make(chan struct{}), wg: sync.WaitGroup{}}
}

// Update turns the automatic runs on or off, and follows the feed of the shown vault in the background when it turned
// them on.
func (a *Automatic) Update(parent context.Context, isOn bool) {
	if wasOn := a.isOn.Swap(isOn); wasOn || !isOn {
		return
	}
	a.wg.Go(func() {
		ctx, cancel := a.withClosing(parent)
		defer cancel()
		vault, err := a.getShownVault(ctx)
		if err != nil {
			return
		}
		if !a.isOn.Load() {
			return
		}
		if err := a.follower.Execute(ctx, vault); err != nil && ctx.Err() == nil {
			a.report("follow the file changes of "+string(vault), err)
		}
	})
}

// HandleEvent follows the feed of the vault an onFilesChanged event names while the automatic runs are on, and
// ignores any other event.
func (a *Automatic) HandleEvent(ctx context.Context, event string) error {
	vault, ok := host.ReadFilesChangedEvent(event)
	if !ok {
		return nil
	}
	return a.Follow(ctx, vault)
}

// Follow starts the waiting recordings of the vault while automatic transcription is on.
func (a *Automatic) Follow(ctx context.Context, vault domain.VaultID) error {
	if !a.isOn.Load() || a.isClosed() {
		return nil
	}
	return a.follower.Execute(ctx, vault)
}

// HandleRunEnd starts the recording at the path again when it changed during the run that ended. It works in
// the goroutine of the run, so closing the runs waits for it.
func (a *Automatic) HandleRunEnd(parent context.Context, vault domain.VaultID, path string) {
	if !a.isOn.Load() || a.isClosed() {
		return
	}
	ctx, cancel := a.withClosing(parent)
	defer cancel()
	if err := a.follower.ExecuteAfterRun(ctx, vault, path); err != nil && ctx.Err() == nil {
		a.report("follow the file changes of "+string(vault), err)
	}
}

func (a *Automatic) isClosed() bool {
	select {
	case <-a.closing:
		return true
	default:
		return false
	}
}

func (a *Automatic) withClosing(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	go func() {
		select {
		case <-a.closing:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

// Close stops the background work and waits for it to end.
func (a *Automatic) Close() {
	close(a.closing)
	a.wg.Wait()
}
