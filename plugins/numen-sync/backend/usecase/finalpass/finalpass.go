// Package finalpass runs one pass over every connected vault of a phone whose application leaves the screen.
package finalpass

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Grace is how long the final pass may take.
const Grace = 20 * time.Second

// Pass is the last pass over one vault, which also sends the notes and removals that still settle.
type Pass interface {
	Flush(ctx context.Context, id domain.VaultID) error
}

// Deps are what the use case needs.
type Deps struct {
	Pass          Pass
	Host          ports.Host
	State         ports.Links
	Clock         ports.Clock
	IsUnreachable func(error) bool
}

// FinalPass passes over every connected vault at once and stops the passes that have not ended within Grace.
type FinalPass struct{ deps Deps }

// NewFinalPass returns the use case over the dependencies.
func NewFinalPass(deps Deps) *FinalPass { return &FinalPass{deps: deps} }

// Execute returns when every pass has ended, and the failures of the passes the person is to see: a vault that cannot
// reach the server, a canceled pass and refused writes are not failures here.
func (u *FinalPass) Execute(ctx context.Context) error {
	ids, err := u.getConnectedIDs(ctx)
	if err != nil {
		return err
	}
	flushCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	failures := make(chan error, len(ids))
	var passes sync.WaitGroup
	for _, id := range ids {
		passes.Go(func() { failures <- u.deps.Pass.Flush(flushCtx, id) })
	}
	ended := make(chan struct{})
	go func() {
		passes.Wait()
		close(ended)
	}()
	graceCtx, endGrace := context.WithCancel(ctx)
	graced := make(chan error, 1)
	go func() { graced <- u.deps.Clock.Wait(graceCtx, Grace) }()
	var graceFailure error
	select {
	case <-ended:
		endGrace()
		if err := <-graced; !u.isIgnored(err) {
			graceFailure = err
		}
	case err := <-graced:
		endGrace()
		if !u.isIgnored(err) {
			graceFailure = err
		}
		cancel()
		<-ended
	}
	close(failures)
	return errors.Join(graceFailure, u.joinFailures(failures))
}

func (u *FinalPass) getConnectedIDs(ctx context.Context) ([]domain.VaultID, error) {
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return nil, err
	}
	var ids []domain.VaultID
	for _, v := range vaults {
		if _, err := u.deps.State.ReadLink(ctx, v.ID); errors.Is(err, vaultlink.ErrNotConnected) {
			continue
		}
		ids = append(ids, v.ID)
	}
	return ids, nil
}

func (u *FinalPass) isIgnored(err error) bool {
	return err == nil || errors.Is(err, context.Canceled) || errors.Is(err, ports.ErrPassCanceled) ||
		u.deps.IsUnreachable(err) || errors.Is(err, sessiondomain.ErrUnreachable) || errors.Is(err, subscriptiondomain.ErrWritesRefused)
}

func (u *FinalPass) joinFailures(failures <-chan error) error {
	var joined []error
	for err := range failures {
		if u.isIgnored(err) {
			continue
		}
		joined = append(joined, err)
	}
	return errors.Join(joined...)
}
