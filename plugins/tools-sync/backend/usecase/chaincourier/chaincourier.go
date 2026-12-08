// Package chaincourier keeps the chain of the core and the chain of the sync server the same.
package chaincourier

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/devicenotice"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	noticeKey      = "device-revoked-others"
	maxRevokeTries = 3
)

// Deps are what the courier needs.
type Deps struct {
	Identity   ports.Identity
	Core       ports.ChainCore
	Chain      ports.Chain
	Endorse    Endorser
	Health     ports.Health
	Clock      ports.Clock
	Sightings  ports.EntrySightings
	Boundaries Boundaries
	Choose     Chooser
}

// Chooser records that the person chose Numen Sync on this device.
type Chooser interface {
	Execute(ctx context.Context) error
}

// Endorser signs the heads the devices of a revoke wrote, so the revoke does not make them unverified.
type Endorser interface {
	Execute(ctx context.Context, revoked [][]byte) error
}

// Boundaries reads the head of each log of the account that holds an entry of the device, verified.
type Boundaries interface {
	Execute(ctx context.Context, device []byte) ([]identity.LogPosition, error)
}

// ErrRevokeBusy means the server found three times that a log of the account moved past the head the revoke recorded.
var ErrRevokeBusy = errors.New("the logs of the account changed while the revoke was published")

// Publish gives the server the chain the core wants it to hold and tells the core the answer.
type Publish struct{ deps Deps }

// NewPublish returns the use case over the dependencies.
func NewPublish(deps Deps) *Publish { return &Publish{deps: deps} }

// Execute publishes the pending chain of the core: an accepted chain is reported as accepted; where another device appended
// first, the core gets the chain the server holds. The heads the revoked devices wrote are endorsed first, while this device is
// still trusted to, and the revoke is signed again with the heads of the logs the revoked devices wrote, and read again when the
// server finds a head moved, at most 3 times (ErrRevokeBusy). A pending chain chooses Numen Sync first: the server must hold the
// chain before a device it adds can join or a device it revokes is refused. It returns whether a chain was pending.
func (u *Publish) Execute(ctx context.Context) (bool, error) {
	pending, err := u.deps.Core.GetChainPublish(ctx)
	if err != nil || !pending.IsPending {
		return false, err
	}
	if err := u.choose(ctx); err != nil {
		return false, err
	}
	for range maxRevokeTries {
		signed, err := u.prepare(ctx, pending.Chain)
		if err != nil {
			return false, err
		}
		_, err = u.deps.Chain.AppendChain(ctx, signed)
		if errors.Is(err, session.ErrRevokeBoundaryStale) {
			continue
		}
		return u.report(ctx, err)
	}
	return false, ErrRevokeBusy
}

func (u *Publish) choose(ctx context.Context) error {
	if u.deps.Choose == nil {
		return nil
	}
	return u.deps.Choose.Execute(ctx)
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

func (u *Publish) prepare(ctx context.Context, pending []byte) ([]byte, error) {
	chain, err := identity.ParseChain(pending)
	if err != nil {
		return nil, err
	}
	stored, err := u.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return nil, err
	}
	prefix, err := identity.ParseChain(stored)
	if err != nil || !chain.IsExtensionOf(prefix) {
		return pending, err
	}
	var revoked [][]byte
	for _, device := range chain.GetRoster().GetRevokedSince(prefix) {
		revoked = append(revoked, device)
	}
	if err := u.deps.Endorse.Execute(ctx, revoked); err != nil {
		return nil, err
	}
	signed := pending
	for _, device := range revoked {
		if signed, err = u.signBoundaries(ctx, device); err != nil {
			return nil, err
		}
	}
	return signed, nil
}

func (u *Publish) signBoundaries(ctx context.Context, device []byte) ([]byte, error) {
	boundaries, err := u.deps.Boundaries.Execute(ctx, device)
	if err != nil {
		return nil, err
	}
	positions := make([]ports.LogPosition, 0, len(boundaries))
	for _, boundary := range boundaries {
		positions = append(positions, ports.LogPosition{Log: boundary.Log, Version: boundary.Version, Hash: boundary.Hash})
	}
	return u.deps.Core.PutRevokeBoundaries(ctx, device, positions)
}

// Adopt gives the core the chain of the server when the server holds a longer one than the core, or one that outranks it at a fork,
// and tells the person when another device added or removed devices lately.
type Adopt struct {
	deps      Deps
	mu        sync.Mutex
	notice    noticeState
	sightings *devicenotice.Sightings
}

// noticeState is what the plugin knows of the notice item at the host: a run starts not knowing it, since the host keeps an item
// across a restart of the plugin.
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

// Execute returns whether the core took a chain.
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

// Choose records that the person chose Numen Sync on this device and gives the core the chain of the server at once, so the vaults
// of the account read right after the choice open with the keys of the newest epoch.
type Choose struct {
	choose Chooser
	adopt  adopter
}

type adopter interface {
	Execute(ctx context.Context) (bool, error)
}

// NewChoose returns the use case over the choice and the adopt the chain loop runs. Choose is optional.
func NewChoose(choose Chooser, adopt *Adopt) *Choose { return &Choose{choose: choose, adopt: adopt} }

// Execute returns the error of the choice or of the adopt.
func (u *Choose) Execute(ctx context.Context) error {
	if err := u.choose.Execute(ctx); err != nil {
		return err
	}
	_, err := u.adopt.Execute(ctx)
	return err
}
