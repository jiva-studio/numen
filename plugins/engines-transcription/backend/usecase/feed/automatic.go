package feed

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// SettingAutomatic is the setting that turns on Transcribe automatically.
const SettingAutomatic = "transcribeAutomatically"

// Automatic transcribes the recordings the file change feed of a vault names while Transcribe automatically is on: on each
// onFilesChanged event of the vault, and over the shown vault when the setting is first read on and
// when it is turned on.
type Automatic struct {
	follower      *Follower
	getShownVault func(ctx context.Context) (domain.VaultID, error)
	report        func(what string, err error)
	isOn          atomic.Bool
	lifetime      context.Context
	stop          context.CancelFunc
	wg            sync.WaitGroup
}

// NewAutomatic returns the automatic runs of the follower, over the vault shown reads when the setting
// turns on. report receives the failures of the background work. The background work ends when ctx ends or Close is called.
func NewAutomatic(
	ctx context.Context, follower *Follower, shown func(ctx context.Context) (domain.VaultID, error), report func(what string, err error),
) *Automatic {
	lifetime, stop := context.WithCancel(ctx)
	return &Automatic{follower: follower, getShownVault: shown, report: report, isOn: atomic.Bool{}, lifetime: lifetime, stop: stop, wg: sync.WaitGroup{}}
}

// UpdateSettings reads SettingAutomatic from values, and follows the feed of the shown vault in the
// background when it turned on.
func (a *Automatic) UpdateSettings(values map[string]string) {
	isOn := values[SettingAutomatic] == "true"
	if wasOn := a.isOn.Swap(isOn); wasOn || !isOn {
		return
	}
	a.wg.Go(func() {
		ctx := a.lifetime
		vault, err := a.getShownVault(ctx)
		if err != nil {
			return
		}
		if err := a.follower.Execute(ctx, vault); err != nil && ctx.Err() == nil {
			a.report("follow the file changes of "+string(vault), err)
		}
	})
}

// HandleEvent follows the feed of the vault an onFilesChanged event names while the setting is on, and
// ignores any other event.
func (a *Automatic) HandleEvent(ctx context.Context, event string) error {
	vault, ok := host.ReadFilesChangedEvent(event)
	if !ok || !a.isOn.Load() {
		return nil
	}
	return a.follower.Execute(ctx, vault)
}

// Close stops the background work and waits for it to end.
func (a *Automatic) Close() {
	a.stop()
	a.wg.Wait()
}
