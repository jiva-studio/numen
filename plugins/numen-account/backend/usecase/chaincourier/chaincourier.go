// Package chaincourier keeps the chain of the core and the chain of the account server the same.
package chaincourier

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/devicenotice"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

const (
	noticeKey = "device-revoked-others"
	maxDetail = 500
)

// Chooser records that the person chose on this device to use the account server.
type Chooser interface {
	Execute(ctx context.Context) error
}

// Deps are what the courier needs. Choose is optional: a link or a revoke the person started chooses the account server
// before its chain goes out.
type Deps struct {
	Identity  ports.Identity
	Core      ports.ChainCore
	Chain     ports.Chain
	Revokes   ports.Revokes
	Health    ports.Health
	Clock     ports.Clock
	Sightings ports.EntrySightings
	Choose    Chooser
}

// Publish gives the server the chain the core wants it to hold and tells the core the answer.
type Publish struct {
	deps  Deps
	stale atomic.Uint32
}

// NewPublish returns the use case over the dependencies.
func NewPublish(deps Deps) *Publish { return &Publish{deps: deps, stale: atomic.Uint32{}} }

// GetStaleChainLength returns the length of a longer chain the server holds, as the core named it at the last Execute;
// 0 for none.
func (u *Publish) GetStaleChainLength() uint32 { return u.stale.Load() }

// Execute publishes the pending chain of the core and returns whether it published one. A revoke first ends the sessions
// of the revoked device at the server, and the core lists the device as signed out. It goes out once the core says it is
// ready: every plugin that keeps logs of the account answered it. A revoke no plugin bounded goes out only when the server
// names no log that holds an entry of the device; otherwise the core holds it until a plugin answers with boundaries. A
// revoke the server refuses for a moved log asks the plugins to answer again, and one it refuses for another reason ends
// with the reason. An accepted chain is reported as accepted; where another device appended first, the core gets the chain
// the server holds. A pending chain chooses the account server on this device: the person linked or removed a device.
func (u *Publish) Execute(ctx context.Context) (bool, error) {
	pending, err := u.deps.Core.GetChainPublish(ctx)
	if err != nil {
		return false, err
	}
	u.stale.Store(pending.StaleChainLength)
	if !pending.IsPending {
		return false, nil
	}
	if u.deps.Choose != nil {
		if err := u.deps.Choose.Execute(ctx); err != nil {
			return false, err
		}
	}
	if len(pending.RevokedDevice) == 0 {
		_, err := u.deps.Chain.AppendChain(ctx, pending.Chain)
		return u.report(ctx, err)
	}
	return u.publishRevoke(ctx, pending)
}

func (u *Publish) publishRevoke(ctx context.Context, pending ports.ChainPublish) (bool, error) {
	device := pending.RevokedDevice
	if pending.Progress == 0 {
		if err := u.signOut(ctx, device); err != nil {
			return false, u.fail(ctx, device, err)
		}
	}
	if !pending.IsReady || (!pending.IsBounded && pending.Progress == ports.RevokeHeld) {
		return false, nil
	}
	if !pending.IsBounded {
		boundaries, err := u.deps.Revokes.GetRevokeBoundaries(ctx, device)
		if err != nil {
			return false, u.fail(ctx, device, err)
		}
		if len(boundaries) > 0 {
			return false, u.deps.Core.PutRevokeProgress(ctx, device, ports.RevokeHeld, "")
		}
	}
	_, err := u.deps.Chain.AppendChain(ctx, pending.Chain)
	if errors.Is(err, session.ErrRevokeBoundaryStale) {
		return false, u.deps.Core.PutRevokeProgress(ctx, device, ports.RevokeBoundaryStale, "")
	}
	if _, isStale := errors.AsType[session.ChainStaleError](err); err != nil && !isStale {
		return false, u.fail(ctx, device, err)
	}
	return u.report(ctx, err)
}

func (u *Publish) signOut(ctx context.Context, device []byte) error {
	if err := u.deps.Revokes.EndDeviceSessions(ctx, device); err != nil && !errors.Is(err, session.ErrNoDevice) {
		return err
	}
	return u.deps.Core.PutRevokeProgress(ctx, device, ports.RevokeSignedOut, "")
}

func (u *Publish) fail(ctx context.Context, device []byte, err error) error {
	if isPassing(err) {
		return err
	}
	return errors.Join(err, u.deps.Core.PutRevokeProgress(ctx, device, ports.RevokeFailed, truncate(err.Error(), maxDetail)))
}

func isPassing(err error) bool {
	return errors.Is(err, session.ErrUnreachable) || errors.Is(err, session.ErrRateLimited) || errors.Is(err, session.ErrUnauthenticated) ||
		errors.Is(err, session.ErrUpdateRequired) || errors.Is(err, session.ErrNoIdentity) || errors.Is(err, session.ErrNoServer) ||
		errors.As(err, new(session.DeviceRevokedError)) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func truncate(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

func (u *Publish) report(ctx context.Context, appended error) (bool, error) {
	if stale, isStale := errors.AsType[session.ChainStaleError](appended); isStale {
		return true, u.deps.Core.PutChainPublished(ctx, false, stale.Head)
	}
	if appended != nil {
		return false, appended
	}
	return true, u.deps.Core.PutChainPublished(ctx, true, nil)
}

// Adopt gives the core the chain of the server when the server holds a longer one than the core, or one that outranks it
// at a fork, and tells the person when another device added or removed devices lately.
type Adopt struct {
	deps      Deps
	mu        sync.Mutex
	notice    noticeState
	sightings *devicenotice.Sightings
}

// noticeState is what the plugin knows of the notice item at the host: a run starts not knowing it, since the host keeps
// an item across a restart of the plugin.
type noticeState int

const (
	noticeUnknown noticeState = iota
	noticeRaised
	noticeCleared
)

// NewAdopt returns the use case over the dependencies.
func NewAdopt(deps Deps) *Adopt {
	return &Adopt{deps: deps, mu: sync.Mutex{}, notice: noticeUnknown, sightings: &devicenotice.Sightings{}}
}

// Execute returns whether the core took a chain. A server that refuses this device as revoked sends the chain that says
// so, and the core takes it.
func (u *Adopt) Execute(ctx context.Context) (bool, error) {
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return false, err
	}
	ownChain, err := identity.ParseChain(own.Chain)
	if err != nil {
		return false, err
	}
	stored, err := u.deps.Chain.GetAccountChain(ctx)
	if revoked, isRevoked := errors.AsType[session.DeviceRevokedError](err); isRevoked && len(revoked.Chain) > 0 {
		adopted := u.deps.Core.AdoptChain(ctx, revoked.Chain)
		return adopted == nil, errors.Join(err, adopted)
	}
	if err != nil {
		return false, err
	}
	parsed, err := identity.ParseChain(stored)
	if err != nil {
		return false, err
	}
	if parsed.Len() <= ownChain.Len() && !parsed.IsPreferredOver(ownChain) {
		return false, u.notify(ctx, ownChain, own.DeviceSignKey)
	}
	if err := u.deps.Core.AdoptChain(ctx, stored); err != nil {
		return false, err
	}
	var forks []identity.Fork
	if fork, isFork := parsed.FindFork(ownChain); isFork {
		forks = append(forks, fork)
	}
	return true, u.notify(ctx, parsed, own.DeviceSignKey, forks...)
}

func (u *Adopt) notify(ctx context.Context, chain identity.Chain, own []byte, forks ...identity.Fork) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.deps.Clock.Now()
	u.recordSightings(ctx, chain, now, forks)
	text := u.sightings.GetLatestNotice(chain, own, now)
	switch {
	case text != "":
		if u.deps.Health.Report(ctx, health.Item{Key: noticeKey, Severity: health.Warning, Text: text}) == nil {
			u.notice = noticeRaised
		}
	case u.notice != noticeCleared && u.deps.Health.Clear(ctx, noticeKey) == nil:
		u.notice = noticeCleared
	}
	return nil
}

func (u *Adopt) recordSightings(ctx context.Context, chain identity.Chain, now time.Time, forks []identity.Fork) {
	if !u.sightings.IsLoaded() {
		u.sightings.Load(u.deps.Sightings.ReadEntrySightings(ctx))
	}
	if seen, isChanged := u.sightings.Record(chain, now, forks); isChanged {
		u.sightings.MarkStored(u.deps.Sightings.WriteEntrySightings(ctx, seen))
	}
}
