package client_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

func (s *subscriptionStub) ListProducts(_ context.Context, req *connect.Request[accountv1.ListProductsRequest]) (*connect.Response[accountv1.ListProductsResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.ListProductsResponse{Products: nil}), nil
}

func (s *subscriptionStub) GetEntitlements(_ context.Context, req *connect.Request[accountv1.GetEntitlementsRequest]) (*connect.Response[accountv1.GetEntitlementsResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.GetEntitlementsResponse{Entitlements: nil}), nil
}

func (s *subscriptionStub) CreatePortalSession(_ context.Context, req *connect.Request[accountv1.CreatePortalSessionRequest]) (*connect.Response[accountv1.CreatePortalSessionResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.CreatePortalSessionResponse{PortalUrl: s.portal}), nil
}

func TestGetSubscription_ReadsTheCancellation(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.state = &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "plus", PeriodEndAt: 1_800_000_000, IsCanceled: true}

	got, err := newSubscriptionClient(address).GetSubscription(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if !got.IsCanceled || !got.PeriodEnd.Equal(time.Unix(1_800_000_000, 0)) {
		t.Errorf("subscription = %+v, want a canceled subscription that ends at 1800000000", got)
	}
}

func TestCreatePortalSession_ReturnsTheAddress(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.portal = "https://portal.example.test/session/1"

	got, err := newSubscriptionClient(address).CreatePortalSession(t.Context())

	if err != nil || got != "https://portal.example.test/session/1" {
		t.Errorf("address = %q, error = %v, want the portal address", got, err)
	}
}

func TestCreatePortalSession_RefusesAnAddressThatIsNotHTTPSOrLoopbackHTTP(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.portal = "http://portal.example.test/session/1"

	if got, err := newSubscriptionClient(address).CreatePortalSession(t.Context()); err == nil {
		t.Errorf("address = %q, want an error for plain http on a public host", got)
	}
}

func TestCreatePortalSession_MapsFailedPreconditionToErrNoActiveSubscription(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.fail = connect.NewError(connect.CodeFailedPrecondition, errors.New("never paid"))

	_, err := newSubscriptionClient(address).CreatePortalSession(t.Context())

	if !errors.Is(err, accountprotocol.ErrNoActiveSubscription) {
		t.Errorf("error = %v, want ErrNoActiveSubscription", err)
	}
}

func (s *subscriptionStub) UnlinkSubscription(_ context.Context, req *connect.Request[accountv1.UnlinkSubscriptionRequest]) (*connect.Response[accountv1.UnlinkSubscriptionResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.actions = append(s.actions, req.Msg.GetRequestId())
	s.mu.Unlock()
	return connect.NewResponse(&accountv1.UnlinkSubscriptionResponse{Subscription: s.state}), nil
}

func (s *subscriptionStub) ResumeSubscription(_ context.Context, req *connect.Request[accountv1.ResumeSubscriptionRequest]) (*connect.Response[accountv1.ResumeSubscriptionResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.actions = append(s.actions, req.Msg.GetRequestId())
	s.mu.Unlock()
	return connect.NewResponse(&accountv1.ResumeSubscriptionResponse{Subscription: s.state}), nil
}

func TestResumeSubscription_ReadsTheSubscriptionThatRenewsAgain(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.state = &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "plus", PeriodEndAt: 1_800_000_000}

	got, err := newSubscriptionClient(address).ResumeSubscription(t.Context(), "renew-plus")
	if err != nil {
		t.Fatal(err)
	}

	if got.IsCanceled || got.Phase != accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE {
		t.Errorf("subscription = %+v, want an active subscription that renews", got)
	}
}

func TestResumeSubscription_MapsFailedPreconditionToErrNoActiveSubscription(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.fail = connect.NewError(connect.CodeFailedPrecondition, errors.New("not scheduled to cancel"))

	_, err := newSubscriptionClient(address).ResumeSubscription(t.Context(), "renew-plus")

	if !errors.Is(err, accountprotocol.ErrNoActiveSubscription) {
		t.Errorf("error = %v, want ErrNoActiveSubscription", err)
	}
}

func TestUnlinkSubscriptionReadsTheRemainingRoleAndActions(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.state = &accountv1.GetSubscriptionResponse{
		Phase:   accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE,
		Role:    accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_OWNER,
		Actions: []accountv1.SubscriptionAction{accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_OPEN_BILLING_PORTAL},
	}
	got, err := newSubscriptionClient(address).UnlinkSubscription(t.Context(), "action-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Role != stub.state.GetRole() || !slices.Equal(got.Actions, stub.state.GetActions()) {
		t.Errorf("role and actions = %v %v, want %v %v", got.Role, got.Actions, stub.state.GetRole(), stub.state.GetActions())
	}
}

func TestUnlinkSubscription_ReportsARefusedSignIn(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.fail = connect.NewError(connect.CodeUnauthenticated, errors.New("the session ended"))

	_, err := newSubscriptionClient(address).UnlinkSubscription(t.Context(), "leave-family")

	if !errors.Is(err, accountprotocol.ErrUnauthenticated) {
		t.Errorf("UnlinkSubscription = %v, want ErrUnauthenticated", err)
	}
}
