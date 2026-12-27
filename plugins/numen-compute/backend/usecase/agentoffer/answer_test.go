package agentoffer_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/agentoffer"
)

func (h *host) checkReports(t *testing.T, want int) {
	t.Helper()
	if h.reports != want {
		t.Errorf("the host received %d reports that the tools changed, want %d", h.reports, want)
	}
}

func TestADeviceThatNeverUsedComputeIsOfferedNothing(t *testing.T) {
	for _, account := range []string{"", "account-1"} {
		kept := &store{isAvailable: false, isKept: false}
		offer, tools := newOfferOf(t, identity{account: account}, liveSessions{token: "", err: nil}, kept)

		offer.Check(t.Context())
		offer.CheckIdentity(t.Context())

		if offer.IsAvailable() || kept.isKept {
			t.Errorf("with the account %q the offer is %v and kept %v, want neither", account, offer.IsAvailable(), kept.isKept)
		}
		tools.checkReports(t, 0)
	}
}

func TestTheOutcomeOfASignInDecidesTheOffer(t *testing.T) {
	for _, tc := range []struct {
		outcome     error
		isAvailable bool
		reports     int
	}{
		{nil, true, 0},
		{session.ErrUnreachable, true, 0},
		{errors.New("the answer cannot be read"), true, 0},
		{session.ErrNoIdentity, false, 1},
		{session.ErrUnauthenticated, false, 1},
		{session.ErrUpdateRequired, false, 1},
		{session.ErrInsecureAddress, false, 1},
	} {
		t.Run(fmt.Sprint(tc.outcome), func(t *testing.T) {
			kept := &store{isAvailable: true, isKept: true}
			offer, tools := newOffer(t, liveSessions{token: "", err: nil}, kept)

			offer.Record(t.Context(), tc.outcome)

			if offer.IsAvailable() != tc.isAvailable || kept.isAvailable != tc.isAvailable {
				t.Errorf("the offer is %v and kept %v, want %v", offer.IsAvailable(), kept.isAvailable, tc.isAvailable)
			}
			tools.checkReports(t, tc.reports)
		})
	}
}

// changingDevice is a device whose identity and session a test changes. While sessionErr is set the session cannot be read.
type changingDevice struct {
	account, token string
	sessionErr     error
}

func (d *changingDevice) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	if err := ctx.Err(); err != nil {
		return session.Identity{}, err
	}
	return identity{account: d.account}.GetPublicIdentity(ctx)
}

func (d *changingDevice) GetLiveAccess(ctx context.Context) (session.Access, error) {
	if err := ctx.Err(); err != nil {
		return session.Access{}, err
	}
	return session.Access{Token: d.token, Addresses: session.Addresses{Server: "", SignInServer: ""}}, d.sessionErr
}

func newOfferOn(t *testing.T, device *changingDevice) (*agentoffer.Offer, *host) {
	t.Helper()
	tools := &host{reports: 0}
	return agentoffer.New(agentoffer.Deps{
		Sessions: device, Identity: device, Store: &store{isAvailable: false, isKept: false}, Tools: tools,
		Report: func(what string, err error) { t.Errorf("%s: %v", what, err) },
	}), tools
}

func TestACheckThatGotNoAnswerIsMadeAgain(t *testing.T) {
	device := &changingDevice{account: "account-1", token: "", sessionErr: errors.New("the host is gone")}
	offer, _ := newOfferOn(t, device)
	offer.CheckIdentity(t.Context())

	device.token, device.sessionErr = "session-1", nil
	offer.CheckIdentity(t.Context())

	if !offer.IsAvailable() {
		t.Error("a device with a live session is offered nothing after a check that got no answer")
	}
}

func TestTheOfferEndsWithTheIdentityAndANewIdentityWithoutASessionOffersNothing(t *testing.T) {
	device := &changingDevice{account: "account-1", token: "session-1", sessionErr: nil}
	offer, tools := newOfferOn(t, device)
	offer.CheckIdentity(t.Context())
	offer.CheckIdentity(t.Context())
	if !offer.IsAvailable() {
		t.Fatal("a device with a live session is offered nothing")
	}
	tools.checkReports(t, 1)

	device.account, device.token = "", ""
	offer.CheckIdentity(t.Context())
	if offer.IsAvailable() {
		t.Error("the offer outlived the identity")
	}
	device.account = "account-2"
	offer.CheckIdentity(t.Context())

	if offer.IsAvailable() {
		t.Error("a new identity without a session is offered the tools")
	}
	tools.checkReports(t, 2)
}
