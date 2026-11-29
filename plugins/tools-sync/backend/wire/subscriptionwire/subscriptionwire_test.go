package subscriptionwire_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/subscriptionwire"
)

type identity struct {
	ports.Identity
	err error
}

func (i identity) GetPublicIdentity(context.Context) (sessiondomain.Identity, error) {
	return sessiondomain.Identity{}, i.err
}

type subscriptions struct {
	ports.Subscriptions
	state subscription.State
	err   error
	asked []string
}

func (s *subscriptions) LinkSubscription(_ context.Context, key string) (subscription.State, error) {
	s.asked = append(s.asked, key)
	return s.state, s.err
}

func newMethods(id identity, source *subscriptions) *subscriptionwire.Subscription {
	return subscriptionwire.New(syncvault.Deps{Identity: id, Subscriptions: source})
}

func TestLinkSubscription_ReturnsTheSubscriptionAfterTheLink(t *testing.T) {
	source := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, PlanID: "plus", QuotaBytes: 100}}

	got, err := newMethods(identity{}, source).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "abcde-fghij"})
	if err != nil {
		t.Fatal(err)
	}

	if got.Refusal != "" || got.Subscription.Phase != api.PhaseActive || got.Subscription.Plan != "plus" || !got.Subscription.HasIdentity {
		t.Errorf("response = %+v, want an active subscription on the plan plus and no refusal", got)
	}
	if len(source.asked) != 1 || source.asked[0] != "abcde-fghij" {
		t.Errorf("keys asked = %v, want the key as typed", source.asked)
	}
}

func TestLinkSubscription_AnswersARefusedKeyWithItsReason(t *testing.T) {
	for name, one := range map[string]struct {
		err  error
		want api.LinkRefusal
	}{
		"unknown key":        {err: subscription.ErrNoSuchKey, want: api.LinkRefusalNoSuchKey},
		"used key":           {err: subscription.ErrKeyUsed, want: api.LinkRefusalKeyUsed},
		"account subscribed": {err: subscription.ErrAlreadySubscribed, want: api.LinkRefusalAlreadySubscribed},
		"payment reversed":   {err: subscription.ErrPaymentReversed, want: api.LinkRefusalPaymentReversed},
		"no billing":         {err: subscription.ErrBillingUnavailable, want: api.LinkRefusalBillingUnavailable},
	} {
		got, err := newMethods(identity{}, &subscriptions{err: one.err}).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "key"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if got.Refusal != one.want {
			t.Errorf("%s: refusal = %q, want %q", name, got.Refusal, one.want)
		}
	}
}

func TestLinkSubscription_AnswersTheWaitInWholeSecondsForTooManyAttempts(t *testing.T) {
	source := &subscriptions{err: subscription.KeyRateLimitedError{RetryAfter: 1500 * time.Millisecond}}

	got, err := newMethods(identity{}, source).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "key"})
	if err != nil {
		t.Fatal(err)
	}

	if got.Refusal != api.LinkRefusalTooManyAttempts || got.RetryAfterSeconds != 2 {
		t.Errorf("response = %+v, want too many attempts and 2 seconds", got)
	}
}

func TestLinkSubscription_ReturnsOtherFailuresAsErrors(t *testing.T) {
	want := errors.New("the server is down")

	_, err := newMethods(identity{}, &subscriptions{err: want}).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "key"})

	if !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}

func TestLinkSubscription_AsksNoServerWhenThisDeviceHasNoIdentity(t *testing.T) {
	source := &subscriptions{}

	_, err := newMethods(identity{err: sessiondomain.ErrNoIdentity}, source).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "key"})

	if !errors.Is(err, sessiondomain.ErrNoIdentity) || len(source.asked) != 0 {
		t.Errorf("error = %v and %d keys asked, want ErrNoIdentity and none", err, len(source.asked))
	}
}
