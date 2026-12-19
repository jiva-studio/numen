package cloud

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

type answeringServer struct {
	subscriptionClient
	answer accountprotocol.Subscription
}

func (s answeringServer) GetSubscription(context.Context) (accountprotocol.Subscription, error) {
	return s.answer, nil
}

func TestSubscriptionAccess_KeepsTheCancellationTheServerSent(t *testing.T) {
	for _, isCanceled := range []bool{true, false} {
		server := answeringServer{answer: accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, IsCanceled: isCanceled}}

		got, err := NewSubscriptionAccess(server).GetSubscription(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		if got.IsCanceled != isCanceled {
			t.Errorf("IsCanceled = %v, want %v", got.IsCanceled, isCanceled)
		}
	}
}

type failingLinkServer struct {
	subscriptionClient
	err error
}

func (s failingLinkServer) LinkSubscription(context.Context, string) (accountprotocol.Subscription, error) {
	return accountprotocol.Subscription{}, s.err
}

func TestSubscriptionAccess_ReturnsTheErrorOfARejectedLicenseKey(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the sync server rejected the key")

	state, err := NewSubscriptionAccess(failingLinkServer{err: rejected}).LinkSubscription(t.Context(), "key")

	if !errors.Is(err, rejected) || state.Phase != 0 {
		t.Errorf("LinkSubscription = %+v, %v, want no state and the error of the server", state, err)
	}
}
