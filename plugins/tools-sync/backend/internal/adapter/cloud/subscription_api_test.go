package cloud_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
)

// endedSessionServer refuses the first call of each change as a server refuses a session that has ended, and records the request id of every call.
type endedSessionServer struct {
	syncv1connect.UnimplementedSubscriptionServiceHandler

	mu  sync.Mutex
	ids []string
}

func (s *endedSessionServer) record(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ids = append(s.ids, id)
	if len(s.ids)%2 == 1 {
		return connect.NewError(connect.CodeUnauthenticated, nil)
	}
	return nil
}

func (s *endedSessionServer) CreateCheckout(_ context.Context, req *connect.Request[syncv1.CreateCheckoutRequest]) (*connect.Response[syncv1.CreateCheckoutResponse], error) {
	if err := s.record(req.Msg.GetRequestId()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&syncv1.CreateCheckoutResponse{CheckoutUrl: "https://pay.creem.io/checkout/1"}), nil
}

func (s *endedSessionServer) ChangePlan(_ context.Context, req *connect.Request[syncv1.ChangePlanRequest]) (*connect.Response[syncv1.ChangePlanResponse], error) {
	if err := s.record(req.Msg.GetRequestId()); err != nil {
		return nil, err
	}
	active := &syncv1.GetSubscriptionResponse{Phase: syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: req.Msg.GetPlan()}
	return connect.NewResponse(&syncv1.ChangePlanResponse{Subscription: active}), nil
}

func (s *endedSessionServer) UnlinkSubscription(_ context.Context, req *connect.Request[syncv1.UnlinkSubscriptionRequest]) (*connect.Response[syncv1.UnlinkSubscriptionResponse], error) {
	if err := s.record(req.Msg.GetRequestId()); err != nil {
		return nil, err
	}
	none := &syncv1.GetSubscriptionResponse{Phase: syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE}
	return connect.NewResponse(&syncv1.UnlinkSubscriptionResponse{Subscription: none}), nil
}

func TestSubscriptionAPI_SendsTheSameRequestIDAgainAfterItSignsInAgain(t *testing.T) {
	server := &endedSessionServer{}
	mux := http.NewServeMux()
	mux.Handle(syncv1connect.NewSubscriptionServiceHandler(server, connect.WithInterceptors(syncprotocol.NewVersionHandlerInterceptor(syncprotocol.Version))))
	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)
	token := "first"
	api := cloud.NewSubscriptionAPI(cloud.Config{
		Address: served.URL, HTTP: served.Client(), Token: func() string { return token },
		Refresh: func(context.Context, string) error { token = "second"; return nil },
	})

	if _, err := api.CreateCheckout(t.Context(), "prod_plus", "checkout-of-plus"); err != nil {
		t.Fatalf("CreateCheckout: %v", err)
	}
	if _, err := api.ChangePlan(t.Context(), "prod_pro", "change-to-pro"); err != nil {
		t.Fatalf("ChangePlan: %v", err)
	}
	if _, err := api.UnlinkSubscription(t.Context(), "leave-the-family"); err != nil {
		t.Fatalf("UnlinkSubscription: %v", err)
	}

	want := []string{"checkout-of-plus", "checkout-of-plus", "change-to-pro", "change-to-pro", "leave-the-family", "leave-the-family"}
	server.mu.Lock()
	defer server.mu.Unlock()
	if !slices.Equal(server.ids, want) {
		t.Errorf("request ids = %v, want %v", server.ids, want)
	}
}
