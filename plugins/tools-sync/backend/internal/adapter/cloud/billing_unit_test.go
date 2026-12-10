package cloud

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

type answeringServer struct {
	subscriptionClient
	answer syncprotocol.Subscription
}

func (s answeringServer) GetSubscription(context.Context) (syncprotocol.Subscription, error) {
	return s.answer, nil
}

func TestSubscriptionAccess_KeepsTheCancellationTheServerSent(t *testing.T) {
	for _, isCanceled := range []bool{true, false} {
		server := answeringServer{answer: syncprotocol.Subscription{Phase: syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, IsCanceled: isCanceled}}

		got, err := NewSubscriptionAccess(server).GetSubscription(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		if got.IsCanceled != isCanceled {
			t.Errorf("IsCanceled = %v, want %v", got.IsCanceled, isCanceled)
		}
	}
}
