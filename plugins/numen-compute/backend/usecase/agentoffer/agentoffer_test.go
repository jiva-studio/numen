package agentoffer_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/agentoffer"
)

type liveSessions struct {
	token string
	err   error
}

func (l liveSessions) GetLiveAccess(context.Context) (session.Access, error) {
	return session.Access{Token: l.token, Addresses: session.Addresses{Server: "", SignInServer: ""}}, l.err
}

type identity struct{ account string }

func (i identity) GetPublicIdentity(context.Context) (session.Identity, error) {
	if i.account == "" {
		return session.Identity{AccountFingerprint: "", DeviceSignKey: nil, Chain: nil}, session.ErrNoIdentity
	}
	return session.Identity{AccountFingerprint: i.account, DeviceSignKey: nil, Chain: nil}, nil
}

type store struct {
	isAvailable bool
	isKept      bool
}

func (s *store) Read() (bool, bool) { return s.isAvailable, s.isKept }

func (s *store) Write(isAvailable bool) error {
	s.isAvailable, s.isKept = isAvailable, true
	return nil
}

type host struct{ reports int }

func (h *host) ReportChanged(context.Context) error {
	h.reports++
	return nil
}

func newOffer(t *testing.T, sessions agentoffer.Sessions, kept *store) (*agentoffer.Offer, *host) {
	t.Helper()
	return newOfferOf(t, identity{account: "account-1"}, sessions, kept)
}

func newOfferOf(t *testing.T, device identity, sessions agentoffer.Sessions, kept *store) (*agentoffer.Offer, *host) {
	t.Helper()
	tools := &host{reports: 0}
	return agentoffer.New(agentoffer.Deps{
		Sessions: sessions, Identity: device, Store: kept, Tools: tools,
		Report: func(what string, err error) { t.Errorf("%s: %v", what, err) },
	}), tools
}

func TestACheckWithALiveSessionOffersTheTool(t *testing.T) {
	kept := &store{isAvailable: false, isKept: false}
	offer, tools := newOffer(t, liveSessions{token: "session-1", err: nil}, kept)

	offer.Check(t.Context())

	if !offer.IsAvailable() || tools.reports != 1 || !kept.isAvailable {
		t.Errorf("available %v, reports %d, kept %v, want true, 1, true", offer.IsAvailable(), tools.reports, kept.isAvailable)
	}
}

func TestACheckWithoutALiveSessionRetainsTheStoredOffer(t *testing.T) {
	kept := &store{isAvailable: true, isKept: true}
	offer, tools := newOffer(t, liveSessions{token: "", err: nil}, kept)

	offer.Check(t.Context())

	if !offer.IsAvailable() || tools.reports != 0 || !kept.isAvailable {
		t.Errorf("available %v, reports %d, kept %v, want true, none, true", offer.IsAvailable(), tools.reports, kept.isAvailable)
	}
}

func TestACheckWithoutAnIdentityWithdrawsTheStoredOffer(t *testing.T) {
	kept := &store{isAvailable: true, isKept: true}
	offer, tools := newOfferOf(t, identity{account: ""}, liveSessions{token: "", err: nil}, kept)

	offer.Check(t.Context())

	if offer.IsAvailable() || tools.reports != 1 || kept.isAvailable {
		t.Errorf("available %v, reports %d, kept %v, want false, 1, false", offer.IsAvailable(), tools.reports, kept.isAvailable)
	}
}

func TestACheckThatCannotReadTheSessionKeepsTheAnswerAndEndsTheWait(t *testing.T) {
	kept := &store{isAvailable: true, isKept: true}
	offer, tools := newOffer(t, liveSessions{token: "", err: errors.New("the host is gone")}, kept)

	offer.Check(t.Context())
	offer.WaitFirstAnswer(t.Context())

	if !offer.IsAvailable() || tools.reports != 0 {
		t.Errorf("available %v, reports %d, want true and none", offer.IsAvailable(), tools.reports)
	}
}

// waitingHost is a host whose answer to a notification comes with the end of the call.
type waitingHost struct {
	called chan struct{}
	ended  atomic.Bool
}

func (h *waitingHost) ReportChanged(ctx context.Context) error {
	h.called <- struct{}{}
	<-ctx.Done()
	h.ended.Store(true)
	return fmt.Errorf("canceled: %w", ctx.Err())
}

type refusingHost struct{ err error }

func (h refusingHost) ReportChanged(context.Context) error { return h.err }

func newOfferTo(tools agentoffer.Tools, kept *store, report agentoffer.ReportFault) *agentoffer.Offer {
	return agentoffer.New(agentoffer.Deps{
		Sessions: liveSessions{token: "session-1", err: nil}, Identity: identity{account: "account-1"}, Store: kept, Tools: tools, Report: report,
	})
}

func TestANotificationThatEndsWithItsContextIsNoFaultAndStaysUndelivered(t *testing.T) {
	kept := &store{isAvailable: false, isKept: false}
	tools := &waitingHost{called: make(chan struct{}, 2)}
	offer := newOfferTo(tools, kept, func(what string, err error) { t.Errorf("reported %s: %v, want nothing", what, err) })
	for range 2 {
		ctx, cancel := context.WithCancel(t.Context())
		checked := make(chan struct{})
		go func() {
			defer close(checked)
			offer.CheckIdentity(ctx)
		}()

		select {
		case <-tools.called:
		case <-checked:
			t.Error("the host was not notified, want it notified until the notification is delivered")
		}
		cancel()
		<-checked
	}

	if kept.isKept {
		t.Error("the answer was kept as delivered, want the next start to notify the host")
	}
}

func TestANotificationTheHostRefusesIsReported(t *testing.T) {
	refusal := errors.New("the host is gone")
	var reported []error
	offer := newOfferTo(refusingHost{err: refusal}, &store{isAvailable: false, isKept: false}, func(_ string, err error) { reported = append(reported, err) })

	offer.Check(t.Context())

	if len(reported) != 1 || !errors.Is(reported[0], refusal) {
		t.Errorf("reported %v, want the refusal once", reported)
	}
}

func TestTheWaitForTheEndOfTheWatchReturnsAfterItsNotificationEnded(t *testing.T) {
	tools := &waitingHost{called: make(chan struct{}, 1)}
	offer := newOfferTo(tools, &store{isAvailable: false, isKept: false}, func(what string, err error) { t.Errorf("reported %s: %v, want nothing", what, err) })
	ctx, cancel := context.WithCancel(t.Context())
	offer.StartWatch(ctx, nil)
	<-tools.called

	cancel()
	offer.WaitWatchEnd()

	if !tools.ended.Load() {
		t.Error("the watch still notifies the host after the wait for its end")
	}
}

func TestNoWatchStartsAfterTheWaitForItsEnd(t *testing.T) {
	tools := &waitingHost{called: make(chan struct{}, 1)}
	offer := newOfferTo(tools, &store{isAvailable: false, isKept: false}, func(what string, err error) { t.Errorf("reported %s: %v, want nothing", what, err) })

	offer.WaitWatchEnd()
	offer.StartWatch(t.Context(), nil)
	offer.WaitWatchEnd()

	if len(tools.called) != 0 {
		t.Error("a watch started after the wait for its end")
	}
}
