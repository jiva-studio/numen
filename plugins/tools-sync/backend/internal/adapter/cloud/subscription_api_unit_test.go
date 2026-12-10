package cloud

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
)

// endedSessionServer refuses the first call of each change as a server refuses a session that has ended, and records the request id of every call.
type endedSessionServer struct {
	t   *testing.T
	mu  sync.Mutex
	ids []string
}

// record stores the request id and reports whether the call is the first of its change, which the server refuses.
func (s *endedSessionServer) record(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ids = append(s.ids, id)

	return len(s.ids)%2 == 1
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
	case syncv1connect.SubscriptionServiceCreateCheckoutProcedure:
		var req syncv1.CreateCheckoutRequest
		err = wiretest.DecodeMessage(raw, &req)
		id = req.GetRequestId()
		encode = func() ([]byte, error) {
			return wiretest.EncodeMessage(&syncv1.CreateCheckoutResponse{CheckoutUrl: "https://pay.creem.io/checkout/1"})
		}
	case syncv1connect.SubscriptionServiceChangePlanProcedure:
		var req syncv1.ChangePlanRequest
		err = wiretest.DecodeMessage(raw, &req)
		id = req.GetRequestId()
		active := &syncv1.GetSubscriptionResponse{Phase: syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: req.GetPlan()}
		encode = func() ([]byte, error) {
			return wiretest.EncodeMessage(&syncv1.ChangePlanResponse{Subscription: active})
		}
	case syncv1connect.SubscriptionServiceUnlinkSubscriptionProcedure:
		var req syncv1.UnlinkSubscriptionRequest
		err = wiretest.DecodeMessage(raw, &req)
		id = req.GetRequestId()
		none := &syncv1.GetSubscriptionResponse{Phase: syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE}
		encode = func() ([]byte, error) {
			return wiretest.EncodeMessage(&syncv1.UnlinkSubscriptionResponse{Subscription: none})
		}
	default:
		s.t.Errorf("unexpected path %q", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		s.t.Errorf("decode the request of %q: %v", r.URL.Path, err)
	}
	if s.record(id) {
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
