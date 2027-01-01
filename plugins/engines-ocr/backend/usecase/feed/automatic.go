package feed

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
)

// Automatic follows file changes while recognition is enabled.
type Automatic struct {
	follower      *Follower
	getShownVault func(ctx context.Context) (domain.VaultID, error)
	report        func(what string, err error)
	mode          atomic.Pointer[settings.RecognizeMode]
	closing       chan struct{}
	wg            sync.WaitGroup
}

// NewAutomatic starts following the shown vault when an automatic mode is selected.
func NewAutomatic(
	follower *Follower, shown func(ctx context.Context) (domain.VaultID, error), report func(what string, err error),
) *Automatic {
	return &Automatic{follower: follower, getShownVault: shown, report: report, mode: atomic.Pointer[settings.RecognizeMode]{}, closing: make(chan struct{}), wg: sync.WaitGroup{}}
}

// UpdateSettings follows the shown vault when an active mode changes.
func (a *Automatic) UpdateSettings(parent context.Context, values map[string]string) {
	mode := settings.ParseRecognizeMode(values)
	previous := a.mode.Swap(&mode)
	if mode == settings.ModeOff || (previous != nil && *previous == mode) {
		return
	}
	a.wg.Go(func() {
		ctx, cancel := a.withClosing(parent)
		defer cancel()
		vault, err := a.getShownVault(ctx)
		if err != nil {
			return
		}
		if err := a.follower.Execute(ctx, vault, a.getMode()); err != nil && ctx.Err() == nil {
			a.report("follow the file changes of "+string(vault), err)
		}
	})
}

func (a *Automatic) getMode() settings.RecognizeMode {
	if mode := a.mode.Load(); mode != nil {
		return *mode
	}
	return settings.ModeOff
}

// HandleEvent follows the feed of the vault an onFilesChanged event names while the setting is on, and
// ignores any other event.
func (a *Automatic) HandleEvent(ctx context.Context, event string) error {
	vault, ok := host.ReadFilesChangedEvent(event)
	if !ok {
		return nil
	}
	return a.follower.Execute(ctx, vault, a.getMode())
}

// HandleRunEnd starts the scan at the path again when it changed during the run that ended. It works in
// the goroutine of the run, so closing the runs waits for it.
func (a *Automatic) HandleRunEnd(parent context.Context, vault domain.VaultID, path string) {
	mode := a.getMode()
	if mode == settings.ModeOff || a.isClosed() {
		return
	}
	ctx, cancel := a.withClosing(parent)
	defer cancel()
	if err := a.follower.ExecuteAfterRun(ctx, vault, path, mode); err != nil && ctx.Err() == nil {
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
