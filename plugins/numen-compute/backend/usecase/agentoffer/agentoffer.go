// Package agentoffer keeps whether this device can offer the agent the tools of Numen Compute: while it holds an
// identity and the last sign-in, which a use of Compute by the person made, gave it a session. The offer never signs
// in itself. The answer is kept across restarts, and the host is notified each time it changes, so the host lists the
// tools of the plugin again.
package agentoffer

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
)

// Sessions reads the session of this device without signing in or creating an identity.
type Sessions interface {
	// GetLiveAccess returns the access of a live session, with an empty token where no session lives or the device
	// holds no identity.
	GetLiveAccess(ctx context.Context) (session.Access, error)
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

// Offer is whether the tools of Numen Compute can be offered. It starts from the answer the store keeps, which
// is the last answer the host was notified of, so the host lists what the plugin offers until an answer differs.
type Offer struct {
	deps Deps

	mu          sync.Mutex
	isAvailable bool
	isDelivered bool
	account     string
	isSettled   bool
	answered    chan struct{}
	watchEnded  chan struct{}
}

// New returns the offer with the answer the store keeps, or none.
func New(deps Deps) *Offer {
	isAvailable, _ := deps.Store.Read()
	return &Offer{
		deps: deps, mu: sync.Mutex{}, isAvailable: isAvailable, isDelivered: true, account: "", isSettled: false,
		answered: make(chan struct{}), watchEnded: nil,
	}
}

// IsAvailable reports whether the device held an identity and a session at the last answer.
func (o *Offer) IsAvailable() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.isAvailable
}

// WaitFirstAnswer returns once this process has an answer or has ended its first check, or when ctx ends.
func (o *Offer) WaitFirstAnswer(ctx context.Context) {
	select {
	case <-o.answered:
	case <-ctx.Done():
	}
}

// Check reads the identity and the live session of this device, without signing in: no identity makes the tool
// unavailable and a live session makes it available. Without a live session the last answer stays, as a session lives
// only in the process that opened it.
func (o *Offer) Check(ctx context.Context) {
	defer o.signalFirstAnswer()
	account, err := o.readAccount(ctx)
	if err != nil {
		return
	}
	o.mu.Lock()
	o.account, o.isSettled = account, false
	o.mu.Unlock()
	access, err := o.deps.Sessions.GetLiveAccess(ctx)
	if err != nil {
		return
	}
	switch {
	case account == "":
		o.take(ctx, false)
	case access.Token != "":
		o.take(ctx, true)
	}
	o.mu.Lock()
	o.isSettled = o.account == account
	o.mu.Unlock()
}

// CheckIdentity checks again where the identity of this device appeared, went or moved to another account since the
// last check, where the last check got no answer, or where the host was not notified of the last answer.
func (o *Offer) CheckIdentity(ctx context.Context) {
	account, err := o.readAccount(ctx)
	if err != nil {
		return
	}
	o.mu.Lock()
	isSame := o.isSettled && o.isDelivered && o.account == account
	o.mu.Unlock()
	if !isSame {
		o.Check(ctx)
	}
}

// Record takes the outcome of a sign-in: a session makes the tool available, and a missing identity or a refusal makes
// it unavailable. A server that did not answer changes nothing. The store keeps an answer once the host is notified of
// it.
func (o *Offer) Record(ctx context.Context, outcome error) {
	isAvailable, isAnswer := readAnswer(outcome)
	if !isAnswer {
		return
	}
	o.take(ctx, isAvailable)
}

func (o *Offer) take(ctx context.Context, isAvailable bool) {
	defer o.signalFirstAnswer()
	o.mu.Lock()
	isChanged := !o.isDelivered || o.isAvailable != isAvailable
	o.isAvailable = isAvailable
	o.isDelivered = !isChanged
	o.mu.Unlock()
	if !isChanged {
		return
	}
	if err := o.deps.Tools.ReportChanged(ctx); err != nil {
		// A call that ended with its context is no fault: the answer stays undelivered, and a later check notifies the host.
		if ctx.Err() != nil {
			return
		}
		o.deps.Report("notify the host that the tools changed", err)
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.isAvailable != isAvailable {
		return
	}
	o.isDelivered = true
	if err := o.deps.Store.Write(isAvailable); err != nil {
		o.deps.Report("keep the offer of the tools of Compute to the agent", err)
	}
}

func (o *Offer) signalFirstAnswer() {
	o.mu.Lock()
	defer o.mu.Unlock()
	select {
	case <-o.answered:
	default:
		close(o.answered)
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
// first call starts it, and none after WaitWatchEnd does.
func (o *Offer) StartWatch(ctx context.Context, ticks <-chan time.Time) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.watchEnded != nil {
		return
	}
	ended := make(chan struct{})
	o.watchEnded = ended
	go func() {
		defer close(ended)
		o.runWatch(ctx, ticks)
	}()
}

// WaitWatchEnd returns once the watch has ended, after the caller ended its context. No watch starts after it.
func (o *Offer) WaitWatchEnd() {
	<-o.closeWatch()
}

func (o *Offer) closeWatch() <-chan struct{} {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.watchEnded == nil {
		o.watchEnded = make(chan struct{})
		close(o.watchEnded)
	}
	return o.watchEnded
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
