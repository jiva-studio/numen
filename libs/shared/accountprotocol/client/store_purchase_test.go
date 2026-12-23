package client_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
)

const (
	purchaserID   = "5f0c8a3e-6b1d-4c27-9e42-7d3a1b9c0e64"
	purchaseToken = "invented-token-1"
	googlePlay    = accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY
)

// storePurchaseStub is the account server for the purchases in an app store. It answers one client at a time.
type storePurchaseStub struct {
	accountv1connect.UnimplementedSubscriptionServiceHandler

	fail        error
	purchaserID string
	state       *accountv1.GetSubscriptionResponse
	prepared    []*accountv1.PrepareStorePurchaseRequest
	reported    []*accountv1.ReportStorePurchaseRequest
	restored    []*accountv1.RestoreStorePurchaseRequest
}

func (s *storePurchaseStub) PrepareStorePurchase(_ context.Context, req *connect.Request[accountv1.PrepareStorePurchaseRequest]) (*connect.Response[accountv1.PrepareStorePurchaseResponse], error) {
	s.prepared = append(s.prepared, req.Msg)
	if s.fail != nil {
		return nil, s.fail
	}
	return connect.NewResponse(&accountv1.PrepareStorePurchaseResponse{PurchaserId: s.purchaserID}), nil
}

func (s *storePurchaseStub) ReportStorePurchase(_ context.Context, req *connect.Request[accountv1.ReportStorePurchaseRequest]) (*connect.Response[accountv1.ReportStorePurchaseResponse], error) {
	s.reported = append(s.reported, req.Msg)
	if s.fail != nil {
		return nil, s.fail
	}
	return connect.NewResponse(&accountv1.ReportStorePurchaseResponse{Subscription: s.state}), nil
}

func (s *storePurchaseStub) RestoreStorePurchase(_ context.Context, req *connect.Request[accountv1.RestoreStorePurchaseRequest]) (*connect.Response[accountv1.RestoreStorePurchaseResponse], error) {
	s.restored = append(s.restored, req.Msg)
	if s.fail != nil {
		return nil, s.fail
	}
	return connect.NewResponse(&accountv1.RestoreStorePurchaseResponse{Subscription: s.state}), nil
}

func serveStorePurchases(t *testing.T, stub *storePurchaseStub, serverVersion uint32) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewSubscriptionServiceHandler(stub, connect.WithInterceptors(accountprotocol.NewVersionHandlerInterceptor(serverVersion))))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

func newPurchaseRefusal(t *testing.T, reason accountv1.StorePurchaseError) error {
	t.Helper()
	return newDetailedError(t, connect.CodeFailedPrecondition, &accountv1.StorePurchaseFailed{Error: reason})
}

func TestPrepareStorePurchase_SendsThePlanAndTheStoreAndReturnsThePurchaserID(t *testing.T) {
	t.Parallel()
	stub := &storePurchaseStub{purchaserID: purchaserID}

	got, err := newSubscriptionClient(serveStorePurchases(t, stub, accountprotocol.Version)).PrepareStorePurchase(t.Context(), "plus", googlePlay)

	if err != nil || got != purchaserID {
		t.Errorf("PrepareStorePurchase = %q, %v; want the purchaser id of the server", got, err)
	}
	want := &accountv1.PrepareStorePurchaseRequest{Plan: "plus", Store: googlePlay}
	if len(stub.prepared) != 1 || !proto.Equal(stub.prepared[0], want) {
		t.Errorf("the server got %v, want one request %v", stub.prepared, want)
	}
}

func TestPrepareStorePurchase_RefusesAnAnswerWithoutAPurchaserID(t *testing.T) {
	t.Parallel()
	address := serveStorePurchases(t, &storePurchaseStub{purchaserID: ""}, accountprotocol.Version)

	if got, err := newSubscriptionClient(address).PrepareStorePurchase(t.Context(), "plus", googlePlay); err == nil {
		t.Errorf("PrepareStorePurchase = %q without an error, want an error for an answer with no id", got)
	}
}

func TestReportStorePurchase_SendsTheTokenAndReturnsTheSubscription(t *testing.T) {
	t.Parallel()
	stub := &storePurchaseStub{state: &accountv1.GetSubscriptionResponse{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "plus", Store: googlePlay,
	}}

	got, err := newSubscriptionClient(serveStorePurchases(t, stub, accountprotocol.Version)).ReportStorePurchase(t.Context(), googlePlay, purchaseToken)

	if err != nil || got.PlanID != "plus" || got.Phase != accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE || got.Store != googlePlay {
		t.Errorf("ReportStorePurchase = %+v, %v; want the active plan plus of Google Play", got, err)
	}
	want := &accountv1.ReportStorePurchaseRequest{Store: googlePlay, PurchaseToken: purchaseToken}
	if len(stub.reported) != 1 || !proto.Equal(stub.reported[0], want) {
		t.Errorf("the server got %v, want one request %v", stub.reported, want)
	}
}

func TestStorePurchaseCalls_MapServerFailuresToTheErrorsOfThePackage(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		err  error
		want error
	}{
		"a running subscription":       {err: connect.NewError(connect.CodeAlreadyExists, errors.New("running")), want: accountprotocol.ErrAlreadySubscribed},
		"an unknown plan":              {err: connect.NewError(connect.CodeInvalidArgument, errors.New("no plan")), want: accountprotocol.ErrUnknownPlan},
		"a server without the store":   {err: connect.NewError(connect.CodeUnimplemented, errors.New("no store")), want: accountprotocol.ErrBillingUnavailable},
		"an unknown purchase":          {err: connect.NewError(connect.CodeNotFound, errors.New("no purchase")), want: accountprotocol.ErrUnknownPurchase},
		"a store that does not answer": {err: connect.NewError(connect.CodeUnavailable, errors.New("down")), want: accountprotocol.ErrUnreachable},
		"a refused session":            {err: connect.NewError(connect.CodeUnauthenticated, errors.New("no")), want: accountprotocol.ErrUnauthenticated},
		"another subscription":         {err: newPurchaseRefusal(t, accountv1.StorePurchaseError_STORE_PURCHASE_ERROR_ALREADY_SUBSCRIBED), want: accountprotocol.ErrAlreadySubscribed},
		"another account":              {err: newPurchaseRefusal(t, accountv1.StorePurchaseError_STORE_PURCHASE_ERROR_OTHER_ACCOUNT), want: accountprotocol.ErrPurchaseOfOtherAccount},
		"an ended purchase":            {err: newPurchaseRefusal(t, accountv1.StorePurchaseError_STORE_PURCHASE_ERROR_ENDED), want: accountprotocol.ErrPurchaseEnded},
	} {
		client := newSubscriptionClient(serveStorePurchases(t, &storePurchaseStub{fail: one.err}, accountprotocol.Version))

		_, prepareErr := client.PrepareStorePurchase(t.Context(), "plus", googlePlay)
		_, reportErr := client.ReportStorePurchase(t.Context(), googlePlay, purchaseToken)
		_, restoreErr := client.RestoreStorePurchase(t.Context(), googlePlay, purchaseToken)

		for call, err := range map[string]error{"PrepareStorePurchase": prepareErr, "ReportStorePurchase": reportErr, "RestoreStorePurchase": restoreErr} {
			if !errors.Is(err, one.want) {
				t.Errorf("%s of %s = %v, want %v", call, name, err, one.want)
			}
		}
	}
}

func TestReportStorePurchase_KeepsAnUnknownReason(t *testing.T) {
	t.Parallel()
	for name, reason := range map[string]accountv1.StorePurchaseError{"unspecified": 0, "unknown": 99} {
		client := newSubscriptionClient(serveStorePurchases(t, &storePurchaseStub{fail: newPurchaseRefusal(t, reason)}, accountprotocol.Version))

		_, err := client.ReportStorePurchase(t.Context(), googlePlay, purchaseToken)

		if connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("%s reason = %v, want the Connect error kept", name, err)
		}
		for _, wrong := range []error{accountprotocol.ErrAlreadySubscribed, accountprotocol.ErrPurchaseOfOtherAccount, accountprotocol.ErrPurchaseEnded, accountprotocol.ErrUnknownPurchase} {
			if errors.Is(err, wrong) {
				t.Errorf("%s reason = %v, want no reason this version knows", name, err)
			}
		}
	}
}

func TestPrepareStorePurchase_ReadsTheWaitOfTheLimit(t *testing.T) {
	t.Parallel()
	limit := newDetailedError(t, connect.CodeResourceExhausted, &accountv1.RateLimited{RetryAfterSeconds: 30})
	client := newSubscriptionClient(serveStorePurchases(t, &storePurchaseStub{fail: limit}, accountprotocol.Version))

	_, err := client.PrepareStorePurchase(t.Context(), "plus", googlePlay)

	if limited, isLimited := errors.AsType[accountprotocol.RateLimitedError](err); !isLimited || limited.RetryAfter != 30*time.Second {
		t.Errorf("PrepareStorePurchase = %v, want RateLimitedError after 30 seconds", err)
	}
}

func TestReportStorePurchase_ReportsAServerOfAnotherVersionAsUpdateRequired(t *testing.T) {
	t.Parallel()
	address := serveStorePurchases(t, &storePurchaseStub{}, accountprotocol.Version+1)

	if _, err := newSubscriptionClient(address).ReportStorePurchase(t.Context(), googlePlay, purchaseToken); !errors.Is(err, accountprotocol.ErrUpdateRequired) {
		t.Errorf("ReportStorePurchase = %v, want ErrUpdateRequired", err)
	}
}

func TestRestoreStorePurchase_SendsTheTokenAndReturnsTheSubscription(t *testing.T) {
	t.Parallel()
	stub := &storePurchaseStub{state: &accountv1.GetSubscriptionResponse{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "plus", Store: googlePlay,
	}}

	got, err := newSubscriptionClient(serveStorePurchases(t, stub, accountprotocol.Version)).RestoreStorePurchase(t.Context(), googlePlay, purchaseToken)

	if err != nil || got.PlanID != "plus" || got.Phase != accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE || got.Store != googlePlay {
		t.Errorf("RestoreStorePurchase = %+v, %v; want the active plan plus of Google Play", got, err)
	}
	want := &accountv1.RestoreStorePurchaseRequest{Store: googlePlay, PurchaseToken: purchaseToken}
	if len(stub.restored) != 1 || !proto.Equal(stub.restored[0], want) {
		t.Errorf("the server got %v, want one request %v", stub.restored, want)
	}
}

func TestRestoreStorePurchase_RefusesAnAnswerWithoutASubscription(t *testing.T) {
	t.Parallel()
	address := serveStorePurchases(t, &storePurchaseStub{}, accountprotocol.Version)

	if got, err := newSubscriptionClient(address).RestoreStorePurchase(t.Context(), googlePlay, purchaseToken); err == nil {
		t.Errorf("RestoreStorePurchase = %+v without an error, want an error for an answer with no subscription", got)
	}
}
