// Package devicelink links a device to the account of this device and removes one from it: it carries the link
// between the device that has the account and the device that joins it, lists the devices of the account and
// revokes one.
package devicelink

import (
	"context"
	"io"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// IdentityRecord is the identity this device keeps: a link reads it, and a link and a revoke extend its chain.
type IdentityRecord interface {
	// ReadState returns the record and the chain of this device, or identity.ErrNoIdentity.
	ReadState(ctx context.Context) (identitylib.State, error)
	// ReadIdentity returns the identity of this device as the person sees it, or identity.ErrNoIdentity.
	ReadIdentity(ctx context.Context) (identitydomain.Identity, error)
	// CheckReplaceable returns nil when this device holds no identity that can be used or one whose backup is not made, which a
	// join replaces, and identity.ErrIdentityExists when it holds a backed up one.
	CheckReplaceable(ctx context.Context) error
	// AdoptChain keeps chain in place of the chain of state when it extends it, and returns the state it makes.
	AdoptChain(ctx context.Context, state identitylib.State, chain identitylib.Chain) (identitylib.State, error)
	// WriteJoined keeps the record and the chain of this device once it joined an account, in place of an identity whose backup
	// is not made (identity.ErrIdentityExists for a backed up one, identity.ErrChainOutdated for a chain shorter than one of the
	// account this device has held).
	WriteJoined(ctx context.Context, record identitylib.Record, chain identitylib.Chain) error
}

// DeviceName gives the name a device is listed under in the device chain.
type DeviceName interface {
	// GetInstanceName returns the human-readable name of this machine.
	GetInstanceName() string
}

// Clock is the time source of an installation: the time now and a signal after a delay.
type Clock interface {
	Now() time.Time
	StartTimer(d time.Duration) <-chan time.Time
}

// Deps groups the collaborators the link use cases are made from; each use case keeps the ones it calls.
type Deps struct {
	record  IdentityRecord
	names   DeviceName
	clock   Clock
	random  io.Reader
	links   linkHold
	revokes revokeHold

	answerers RevokeAnswerers
}

// NewDeps returns the dependencies of the link use cases over the identity record and the links in progress. Keys
// are drawn from random.
func NewDeps(record IdentityRecord, names DeviceName, clock Clock, random machineport.Entropy, links *Links) Deps {
	return Deps{record: record, names: names, clock: clock, random: random, links: links.store, revokes: links.revokes, answerers: noAnswerers{}}
}

// WithRevokeAnswerers returns the dependencies with the plugins a pending revoke waits for.
func (d Deps) WithRevokeAnswerers(answerers RevokeAnswerers) Deps {
	d.answerers = answerers
	return d
}

// WithKeys returns the dependencies whose removals of devices are kept in the key store keys returns, so a restart of the app does
// not end them. The links keep the first key store they are given.
func (d Deps) WithKeys(keys func() pluginport.KeyStore) Deps {
	d.revokes.attach(keys)
	return d
}

func (d Deps) getHost() linkHost {
	return linkHost{record: d.record, clock: d.clock}
}

func (d Deps) getRevocation() revocation {
	return revocation{record: d.record, clock: d.clock, random: d.random}
}

// Links keeps the link in progress, in memory alone, and the removals of devices that wait for the server. The use cases of the
// windows and of the plugins of one installation share one.
type Links struct {
	store   linkHold
	revokes revokeHold
	signal  changeSource
}

// NewLinks returns links with no link in progress and no removal that waits.
func NewLinks() *Links {
	signal := &changeSignal{}
	return &Links{store: newLinkStore(signal), revokes: newRevokeStore(signal), signal: signal}
}

// IsPresent reports whether a link is in progress, which puts a device that joins an account on the way to an identity.
func (l *Links) IsPresent(_ context.Context) bool {
	store, release := l.store.hold()
	defer release()
	return store.current != nil && !store.current.isEnded()
}

// HasPendingWork reports whether a link or a revocation waits for a plugin to carry it to the server, or a longer chain of the
// server waits to be adopted. A removal an earlier run left is read back from the key store.
func (l *Links) HasPendingWork(ctx context.Context) bool {
	store, release := l.store.hold()
	defer release()
	return (store.current != nil && !store.current.isEnded()) || l.hasRevokeWork(ctx)
}

// OnChange sets a function that is called when the link in progress or a pending revoke changes. It is called while the
// lock of the links is held, so it returns at once and calls no link use case.
func (l *Links) OnChange(listener func()) { l.signal.subscribe(listener) }

// ClearRemovals forgets the removals of devices that wait or failed, with what the key store keeps of them, once the identity they
// belong to is deleted.
func (l *Links) ClearRemovals(ctx context.Context) error {
	revokes, release := l.revokes.hold(ctx)
	defer release()
	revokes.clearLocked()
	return revokes.entry.erase(ctx)
}

func (l *Links) hasRevokeWork(ctx context.Context) bool {
	revokes, release := l.revokes.hold(ctx)
	defer release()
	return len(revokes.removals.pending) > 0 || revokes.staleLength > 0
}
