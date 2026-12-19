package cloud

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
)

// endedSessionServer refuses the first call of each change as a server refuses a session that has ended, and records the request id of every call.
type endedSessionServer struct {
	t   *testing.T
	mu  sync.Mutex
	ids []string
}

func (s *endedSessionServer) recordRequestID(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ids = append(s.ids, id)

	return len(s.ids)
}

func (s *endedSessionServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		s.t.Errorf("read request body: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	var id string
	var encode func() ([]byte, error)
	switch r.URL.Path {
	case accountv1connect.SubscriptionServiceCreateCheckoutProcedure:
		var req accountv1.CreateCheckoutRequest
		err = wiretest.DecodeMessage(raw, &req)
		id = req.GetRequestId()
		encode = func() ([]byte, error) {
			return wiretest.EncodeMessage(&accountv1.CreateCheckoutResponse{CheckoutUrl: "https://numen.md/pay?_ptxn=txn_1"})
		}
	case accountv1connect.SubscriptionServiceChangePlanProcedure:
		var req accountv1.ChangePlanRequest
		err = wiretest.DecodeMessage(raw, &req)
		id = req.GetRequestId()
		active := &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: req.GetPlan()}
		encode = func() ([]byte, error) {
			return wiretest.EncodeMessage(&accountv1.ChangePlanResponse{Subscription: active})
		}
	case accountv1connect.SubscriptionServiceUnlinkSubscriptionProcedure:
		var req accountv1.UnlinkSubscriptionRequest
		err = wiretest.DecodeMessage(raw, &req)
		id = req.GetRequestId()
		none := &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE}
		encode = func() ([]byte, error) {
			return wiretest.EncodeMessage(&accountv1.UnlinkSubscriptionResponse{Subscription: none})
		}
	default:
		s.t.Errorf("unexpected path %q", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		s.t.Errorf("decode the request of %q: %v", r.URL.Path, err)
	}
	if s.recordRequestID(id)%2 == 1 {
		writeConnectError(s.t, w, http.StatusUnauthorized, "unauthenticated", "expired")
		return
	}
	encoded, err := encode()
	writeProtoBytes(s.t, w, encoded, err)
}

func TestSubscriptionAPI_SendsTheSameRequestIDAgainAfterItSignsInAgain(t *testing.T) {
	server := &endedSessionServer{t: t}
	served := httptest.NewServer(server)
	t.Cleanup(served.Close)
	token := "first"
	api := NewSubscriptionAPI(Config{
		Address: served.URL, SignInAddress: served.URL, HTTP: served.Client(), Token: func() string { return token },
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
