package cloud

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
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

type failingLinkServer struct {
	subscriptionClient
	err error
}

func (s failingLinkServer) LinkSubscription(context.Context, string) (syncprotocol.Subscription, error) {
	return syncprotocol.Subscription{}, s.err
}

func TestSubscriptionAccess_ReturnsTheErrorOfARejectedLicenseKey(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the sync server rejected the key")

	state, err := NewSubscriptionAccess(failingLinkServer{err: rejected}).LinkSubscription(t.Context(), "key")

	if !errors.Is(err, rejected) || state.Phase != 0 {
		t.Errorf("LinkSubscription = %+v, %v, want no state and the error of the server", state, err)
	}
}

type resumingServer struct{ answer syncprotocol.Subscription }

func (s resumingServer) ResumeSubscription(context.Context, string) (syncprotocol.Subscription, error) {
	return s.answer, nil
}

func TestRenewals_ReturnsTheSubscriptionAfterTheResume(t *testing.T) {
	t.Parallel()
	server := resumingServer{answer: syncprotocol.Subscription{Phase: syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, PlanID: "prod_basic"}}

	state, err := NewRenewals(server).ResumeSubscription(t.Context(), "resume-1")

	if err != nil || state.Phase != domain.PhaseActive || state.PlanID != "prod_basic" {
		t.Errorf("ResumeSubscription = %+v, %v, want the active subscription of prod_basic", state, err)
	}
}
