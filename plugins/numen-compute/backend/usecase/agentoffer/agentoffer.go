// Package agentoffer keeps whether this device can offer the agent transcript_create of Numen Compute: while it holds
// an identity and the sign-in server gives it a session. The answer is kept across restarts, and the host is notified
// each time it changes, so the host lists the tools of the plugin again.
package agentoffer

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
)

// Sessions signs this device in without creating an identity.
type Sessions interface {
	// Refresh signs in unless a session lives that differs from failed; it returns session.ErrNoIdentity where the
	// device holds no identity.
	Refresh(ctx context.Context, failed string) error
}

// Identity reads the identity of this device without creating one.
type Identity interface {
	// GetPublicIdentity returns session.ErrNoIdentity where the device holds none.
	GetPublicIdentity(ctx context.Context) (session.Identity, error)
}

// Store keeps the last answer across restarts.
type Store interface {
	// Read returns the answer kept, and false where none is kept.
	Read() (isAvailable bool, isKept bool)
	Write(isAvailable bool) error
}

// Tools is the host that receives the report that the tools of the plugin changed.
type Tools interface {
	ReportChanged(ctx context.Context) error
}

// ReportFault writes a failure that nothing else handles.
type ReportFault func(what string, err error)

// Deps are what the offer needs.
type Deps struct {
	Sessions Sessions
	Identity Identity
	Store    Store
	Tools    Tools
	Report   ReportFault
}

// Offer is whether transcript_create of Numen Compute can be offered. It starts from the answer the store keeps, and
// the first answer this process finds is reported to the host even when it is the kept one, as the host may keep a
// listing of another process.
type Offer struct {
	deps Deps

	mu          sync.Mutex
	isAvailable bool
	isReported  bool
	account     string
	isRead      bool

	watch sync.Once
}

// New returns the offer with the answer the store keeps, or none.
func New(deps Deps) *Offer {
	isAvailable, _ := deps.Store.Read()
	return &Offer{
		deps: deps, mu: sync.Mutex{}, isAvailable: isAvailable, isReported: false, account: "", isRead: false, watch: sync.Once{},
	}
}

// IsAvailable reports whether the device holds an identity and was given a session at the last answer.
func (o *Offer) IsAvailable() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.isAvailable
}

// Check reads the identity of this device, signs in where it has one and no session lives, and takes the answer.
func (o *Offer) Check(ctx context.Context) {
	account, err := o.readAccount(ctx)
	if err != nil {
		return
	}
	o.mu.Lock()
	o.account, o.isRead = account, true
	o.mu.Unlock()
	o.Record(ctx, o.deps.Sessions.Refresh(ctx, ""))
}

// CheckIdentity reads the identity of this device and checks again where it appeared, went or moved to another account
// since it was last read.
func (o *Offer) CheckIdentity(ctx context.Context) {
	account, err := o.readAccount(ctx)
	if err != nil {
		return
	}
	o.mu.Lock()
	isSame := o.isRead && o.account == account
	o.mu.Unlock()
	if !isSame {
		o.Check(ctx)
	}
}

// Record takes the outcome of a sign-in: a session makes the tool available, and a missing identity or a refusal makes
// it unavailable. A server that did not answer changes nothing.
func (o *Offer) Record(ctx context.Context, outcome error) {
	isAvailable, isAnswer := readAnswer(outcome)
	if !isAnswer {
		return
	}
	o.mu.Lock()
	isChanged := !o.isReported || o.isAvailable != isAvailable
	o.isAvailable, o.isReported = isAvailable, true
	if isChanged {
		if err := o.deps.Store.Write(isAvailable); err != nil {
			o.deps.Report("keep the offer of transcription to the agent", err)
		}
	}
	o.mu.Unlock()
	if !isChanged {
		return
	}
	if err := o.deps.Tools.ReportChanged(ctx); err != nil {
		o.deps.Report("tell the host the tools changed", err)
	}
}

func (o *Offer) readAccount(ctx context.Context) (string, error) {
	public, err := o.deps.Identity.GetPublicIdentity(ctx)
	if errors.Is(err, session.ErrNoIdentity) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return public.AccountFingerprint, nil
}

func readAnswer(outcome error) (isAvailable bool, isAnswer bool) {
	if outcome == nil {
		return true, true
	}
	for _, refusal := range []error{
		session.ErrNoIdentity, session.ErrUnauthenticated, session.ErrUpdateRequired, session.ErrInsecureAddress,
	} {
		if errors.Is(outcome, refusal) {
			return false, true
		}
	}
	return false, false
}

// StartWatch checks at once and then at each tick, where the identity of this device changed, until ctx ends. Only the
// first call starts it.
func (o *Offer) StartWatch(ctx context.Context, ticks <-chan time.Time) {
	o.watch.Do(func() { go o.runWatch(ctx, ticks) })
}

func (o *Offer) runWatch(ctx context.Context, ticks <-chan time.Time) {
	o.Check(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			o.CheckIdentity(ctx)
		}
	}
}
