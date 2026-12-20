package cloud

import (
	"context"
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
