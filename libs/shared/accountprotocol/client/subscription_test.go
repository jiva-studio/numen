package client_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
)

type subscriptionStub struct {
	accountv1connect.UnimplementedSubscriptionServiceHandler

	mu       sync.Mutex
	headers  []http.Header
	fail     error
	state    *accountv1.GetSubscriptionResponse
	checkout string
	plans    []*accountv1.Plan
	asked    []string
	actions  []string

	portal string
}

func (s *subscriptionStub) record(header http.Header) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.headers = append(s.headers, header.Clone())
	return s.fail
}

func (s *subscriptionStub) GetSubscription(_ context.Context, req *connect.Request[accountv1.GetSubscriptionRequest]) (*connect.Response[accountv1.GetSubscriptionResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	return connect.NewResponse(s.state), nil
}

func (s *subscriptionStub) CreateCheckout(_ context.Context, req *connect.Request[accountv1.CreateCheckoutRequest]) (*connect.Response[accountv1.CreateCheckoutResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.asked = append(s.asked, req.Msg.GetPlan())
	s.actions = append(s.actions, req.Msg.GetRequestId())
	s.mu.Unlock()
	return connect.NewResponse(&accountv1.CreateCheckoutResponse{CheckoutUrl: s.checkout}), nil
}

func serveSubscriptionStub(tb testing.TB, serverVersion uint32) (*subscriptionStub, string) {
	tb.Helper()
	stub := &subscriptionStub{state: &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE}}
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewSubscriptionServiceHandler(stub, connect.WithInterceptors(accountprotocol.NewVersionHandlerInterceptor(serverVersion))))
	server := httptest.NewServer(mux)
	tb.Cleanup(server.Close)
	return stub, server.URL
}

func newSubscriptionClient(address string) *accountclient.SubscriptionClient {
	return accountclient.NewSubscriptionClient(address, http.DefaultClient, func() string { return "token-of-the-session" })
}

func TestSubscriptionClient_SendsTheVersionAndTheBearerOfTheTokenInEachRequest(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.checkout = "https://pay.example/checkout/1"
	client := newSubscriptionClient(address)

	if _, err := client.GetSubscription(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CreateCheckout(t.Context(), "plus", "action-1"); err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.headers) != 2 {
		t.Fatalf("the server saw %d requests, want 2", len(stub.headers))
	}
	for i, header := range stub.headers {
		if got := header.Get("Authorization"); got != "Bearer token-of-the-session" {
			t.Errorf("request %d: Authorization = %q, want the bearer of the token", i, got)
		}
		if got := header.Get(accountprotocol.HeaderVersion); got != "2" {
			t.Errorf("request %d: %s = %q, want 2", i, accountprotocol.HeaderVersion, got)
		}
	}
}

func TestGetSubscription_ReadsThePhaseAndTheTimesOfTheResponse(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.state = &accountv1.GetSubscriptionResponse{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_GRACE, PeriodEndAt: 1_700_000_000, WritesEndAt: 1_700_604_800, DeleteAt: 1_705_788_800,
	}

	got, err := newSubscriptionClient(address).GetSubscription(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got.Phase != accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_GRACE {
		t.Errorf("phase = %v, want grace", got.Phase)
	}
	if want := time.Unix(1_700_000_000, 0); !got.PeriodEnd.Equal(want) {
		t.Errorf("PeriodEnd = %v, want %v", got.PeriodEnd, want)
	}
	if want := time.Unix(1_700_604_800, 0); !got.WritesEnd.Equal(want) {
		t.Errorf("WritesEnd = %v, want %v", got.WritesEnd, want)
	}
	if want := time.Unix(1_705_788_800, 0); !got.DeleteAt.Equal(want) {
		t.Errorf("DeleteAt = %v, want %v", got.DeleteAt, want)
	}
}

func TestGetSubscription_ReturnsZeroTimesWhenTheServerSentNone(t *testing.T) {
	t.Parallel()
	_, address := serveSubscriptionStub(t, accountprotocol.Version)

	got, err := newSubscriptionClient(address).GetSubscription(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got.Phase != accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE || !got.PeriodEnd.IsZero() || !got.WritesEnd.IsZero() || !got.DeleteAt.IsZero() {
		t.Errorf("subscription = %+v, want phase none and zero times", got)
	}
}

func TestGetSubscription_RefusesAnUnspecifiedPhase(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.state = &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_UNSPECIFIED}

	if _, err := newSubscriptionClient(address).GetSubscription(t.Context()); err == nil {
		t.Error("GetSubscription of an unspecified phase succeeded, want an error")
	}
}

func TestCreateCheckout_ReturnsTheUrlOfTheServer(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.checkout = "https://pay.example/checkout/abc"

	got, err := newSubscriptionClient(address).CreateCheckout(t.Context(), "plus", "action-1")

	if err != nil || got != "https://pay.example/checkout/abc" {
		t.Errorf("url = %q, error = %v, want the url of the server", got, err)
	}
}

func TestCreateCheckout_AcceptsHttpOnALoopbackHost(t *testing.T) {
	t.Parallel()
	for _, url := range []string{"http://127.0.0.1:8080/pay/1", "http://localhost:8080/pay/1", "http://[::1]:8080/pay/1"} {
		stub, address := serveSubscriptionStub(t, accountprotocol.Version)
		stub.checkout = url

		got, err := newSubscriptionClient(address).CreateCheckout(t.Context(), "plus", "action-1")

		if err != nil || got != url {
			t.Errorf("url %q: got %q, error = %v, want the url accepted", url, got, err)
		}
	}
}

func TestCreateCheckout_RefusesAnAddressThatABrowserMustNotOpen(t *testing.T) {
	t.Parallel()
	for name, url := range map[string]string{
		"empty":              "",
		"http remote":        "http://pay.example/checkout/1",
		"file":               "file:///etc/passwd",
		"custom scheme":      "numen://open",
		"javascript":         "javascript:alert(1)",
		"no scheme":          "pay.example/checkout/1",
		"not a url":          "https://%zz",
		"https without host": "https:///checkout",
	} {
		stub, address := serveSubscriptionStub(t, accountprotocol.Version)
		stub.checkout = url

		got, err := newSubscriptionClient(address).CreateCheckout(t.Context(), "plus", "action-1")

		if err == nil {
			t.Errorf("%s: CreateCheckout returned %q, want an error", name, got)
		}
	}
}

func TestSubscriptionClient_MapsServerFailuresToTheErrorsOfThePackage(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		err  error
		want error
	}{
		"already exists":  {err: connect.NewError(connect.CodeAlreadyExists, errors.New("active")), want: accountprotocol.ErrAlreadySubscribed},
		"unimplemented":   {err: connect.NewError(connect.CodeUnimplemented, errors.New("no billing")), want: accountprotocol.ErrBillingUnavailable},
		"unauthenticated": {err: connect.NewError(connect.CodeUnauthenticated, errors.New("no")), want: accountprotocol.ErrUnauthenticated},
		"unavailable":     {err: connect.NewError(connect.CodeUnavailable, errors.New("down")), want: accountprotocol.ErrUnreachable},
		"deadline":        {err: connect.NewError(connect.CodeDeadlineExceeded, errors.New("slow")), want: accountprotocol.ErrUnreachable},
	} {
		stub, address := serveSubscriptionStub(t, accountprotocol.Version)
		stub.fail = one.err
		stub.checkout = "https://pay.example/checkout/1"
		client := newSubscriptionClient(address)

		_, getErr := client.GetSubscription(t.Context())
		_, checkoutErr := client.CreateCheckout(t.Context(), "plus", "action-1")

		if !errors.Is(getErr, one.want) {
			t.Errorf("GetSubscription of %s: error = %v, want %v", name, getErr, one.want)
		}
		if !errors.Is(checkoutErr, one.want) {
			t.Errorf("CreateCheckout of %s: error = %v, want %v", name, checkoutErr, one.want)
		}
	}
}

func TestSubscriptionClient_ReportsAServerOfAnotherVersionAsUpdateRequired(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version+1)
	client := newSubscriptionClient(address)

	_, getErr := client.GetSubscription(t.Context())
	_, checkoutErr := client.CreateCheckout(t.Context(), "plus", "action-1")

	if !errors.Is(getErr, accountprotocol.ErrUpdateRequired) || !errors.Is(checkoutErr, accountprotocol.ErrUpdateRequired) {
		t.Errorf("errors = %v and %v, want ErrUpdateRequired", getErr, checkoutErr)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.headers) != 0 {
		t.Errorf("the server ran %d calls, want none", len(stub.headers))
	}
}

func (s *subscriptionStub) ListPlans(_ context.Context, req *connect.Request[accountv1.ListPlansRequest]) (*connect.Response[accountv1.ListPlansResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.ListPlansResponse{Plans: s.plans}), nil
}

func (s *subscriptionStub) ChangePlan(_ context.Context, req *connect.Request[accountv1.ChangePlanRequest]) (*connect.Response[accountv1.ChangePlanResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.asked = append(s.asked, req.Msg.GetPlan())
	s.actions = append(s.actions, req.Msg.GetRequestId())
	s.mu.Unlock()
	return connect.NewResponse(&accountv1.ChangePlanResponse{Subscription: s.state}), nil
}

func TestGetSubscription_ReadsThePlanTheQuotaAndTheUsedBytes(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.state = &accountv1.GetSubscriptionResponse{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "plus", QuotaBytes: 100 << 30, UsedBytes: 2 << 30,
	}

	got, err := newSubscriptionClient(address).GetSubscription(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got.PlanID != "plus" || got.QuotaBytes != 100<<30 || got.UsedBytes != 2<<30 {
		t.Errorf("subscription = %+v, want the plan plus, the quota of 100 GiB and 2 GiB used", got)
	}
}

func TestGetSubscription_ReadsUsedBytesAboveTheQuota(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.state = &accountv1.GetSubscriptionResponse{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "basic", QuotaBytes: 10 << 30, UsedBytes: 20 << 30,
	}

	got, err := newSubscriptionClient(address).GetSubscription(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got.UsedBytes != 20<<30 || got.QuotaBytes != 10<<30 {
		t.Errorf("subscription = %+v, want 20 GiB used of 10 GiB without a clamp", got)
	}
}

func TestListPlans_ReturnsThePlansInTheOrderOfTheServer(t *testing.T) {
	t.Parallel()
	month, year := accountv1.BillingPeriod_BILLING_PERIOD_MONTH, accountv1.BillingPeriod_BILLING_PERIOD_YEAR
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.plans = []*accountv1.Plan{
		{Id: "basic", Name: "Basic", QuotaBytes: 10 << 30, PriceCents: 500, Currency: "USD", Period: month, IsChargedNow: new(true)},
		{Id: "basic-yearly", Name: "Basic", QuotaBytes: 10 << 30, PriceCents: 4800, Currency: "USD", Period: year, IsChargedNow: new(false)},
		{Id: "plus", Name: "Plus", QuotaBytes: 100 << 30, PriceCents: 1500, Currency: "USD", Period: month, IsRecommended: true, UsageMultiple: 5},
	}

	got, err := newSubscriptionClient(address).ListPlans(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	want := []accountprotocol.Plan{
		{ID: "basic", Name: "Basic", QuotaBytes: 10 << 30, PriceCents: 500, Currency: "USD", Period: month, IsChargedNow: new(true)},
		{ID: "basic-yearly", Name: "Basic", QuotaBytes: 10 << 30, PriceCents: 4800, Currency: "USD", Period: year, IsChargedNow: new(false)},
		{ID: "plus", Name: "Plus", QuotaBytes: 100 << 30, PriceCents: 1500, Currency: "USD", Period: month, IsRecommended: true, UsageMultiple: 5},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plans = %+v, want %+v", got, want)
	}
}

func TestListPlans_SendsTheVersionAndTheBearerOfTheToken(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)

	if _, err := newSubscriptionClient(address).ListPlans(t.Context()); err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.headers) != 1 || stub.headers[0].Get("Authorization") != "Bearer token-of-the-session" {
		t.Errorf("headers = %v, want one request with the bearer of the token", stub.headers)
	}
}

func TestListPlans_ReportsAServerThatSellsNoSubscriptionsAsBillingUnavailable(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.fail = connect.NewError(connect.CodeUnimplemented, errors.New("no billing"))

	_, err := newSubscriptionClient(address).ListPlans(t.Context())

	if !errors.Is(err, accountprotocol.ErrBillingUnavailable) {
		t.Errorf("error = %v, want ErrBillingUnavailable", err)
	}
}

func TestCreateCheckout_SendsThePlanToTheServer(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.checkout = "https://pay.example/checkout/abc"

	if _, err := newSubscriptionClient(address).CreateCheckout(t.Context(), "plus", "action-1"); err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if !slices.Equal(stub.asked, []string{"plus"}) {
		t.Errorf("plans asked = %v, want [plus]", stub.asked)
	}
}

func TestCreateCheckout_ReportsAnUnknownPlan(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.fail = connect.NewError(connect.CodeInvalidArgument, errors.New("no such plan"))

	_, err := newSubscriptionClient(address).CreateCheckout(t.Context(), "gold", "action-1")

	if !errors.Is(err, accountprotocol.ErrUnknownPlan) {
		t.Errorf("error = %v, want ErrUnknownPlan", err)
	}
}

func TestChangePlan_SendsThePlanAndReturnsTheSubscriptionAfterTheChange(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.state = &accountv1.GetSubscriptionResponse{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, PeriodEndAt: 1_700_000_000, Plan: "pro", QuotaBytes: 250 << 30, UsedBytes: 1 << 30,
	}

	got, err := newSubscriptionClient(address).ChangePlan(t.Context(), "pro", "action-1")
	if err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if !slices.Equal(stub.asked, []string{"pro"}) {
		t.Errorf("plans asked = %v, want [pro]", stub.asked)
	}
	if got.Phase != accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE || got.PlanID != "pro" || got.QuotaBytes != 250<<30 || got.UsedBytes != 1<<30 {
		t.Errorf("subscription = %+v, want active on the plan pro with 250 GiB", got)
	}
	if want := time.Unix(1_700_000_000, 0); !got.PeriodEnd.Equal(want) {
		t.Errorf("PeriodEnd = %v, want %v", got.PeriodEnd, want)
	}
}

func TestChangePlan_MapsServerFailuresToTheErrorsOfThePackage(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		err  error
		want error
	}{
		"no active subscription": {err: connect.NewError(connect.CodeFailedPrecondition, errors.New("none")), want: accountprotocol.ErrNoActiveSubscription},
		"same plan":              {err: connect.NewError(connect.CodeAlreadyExists, errors.New("same")), want: accountprotocol.ErrSamePlan},
		"unknown plan":           {err: connect.NewError(connect.CodeInvalidArgument, errors.New("no")), want: accountprotocol.ErrUnknownPlan},
		"unimplemented":          {err: connect.NewError(connect.CodeUnimplemented, errors.New("no billing")), want: accountprotocol.ErrBillingUnavailable},
		"unauthenticated":        {err: connect.NewError(connect.CodeUnauthenticated, errors.New("no")), want: accountprotocol.ErrUnauthenticated},
		"unavailable":            {err: connect.NewError(connect.CodeUnavailable, errors.New("down")), want: accountprotocol.ErrUnreachable},
	} {
		stub, address := serveSubscriptionStub(t, accountprotocol.Version)
		stub.fail = one.err

		_, err := newSubscriptionClient(address).ChangePlan(t.Context(), "plus", "action-1")

		if !errors.Is(err, one.want) {
			t.Errorf("ChangePlan of %s: error = %v, want %v", name, err, one.want)
		}
	}
}

func TestChangePlan_ReportsASamePlanNotAsAnActiveSubscription(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.fail = connect.NewError(connect.CodeAlreadyExists, errors.New("same"))

	_, err := newSubscriptionClient(address).ChangePlan(t.Context(), "plus", "action-1")

	if errors.Is(err, accountprotocol.ErrAlreadySubscribed) {
		t.Errorf("error = %v, want ErrSamePlan and not ErrAlreadySubscribed", err)
	}
}

func TestChangePlan_ReportsAServerOfAnotherVersionAsUpdateRequired(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version+1)

	_, err := newSubscriptionClient(address).ChangePlan(t.Context(), "plus", "action-1")

	if !errors.Is(err, accountprotocol.ErrUpdateRequired) || errors.Is(err, accountprotocol.ErrNoActiveSubscription) {
		t.Errorf("error = %v, want ErrUpdateRequired and not ErrNoActiveSubscription", err)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.headers) != 0 {
		t.Errorf("the server ran %d calls, want none", len(stub.headers))
	}
}

func (s *subscriptionStub) LinkSubscription(_ context.Context, req *connect.Request[accountv1.LinkSubscriptionRequest]) (*connect.Response[accountv1.LinkSubscriptionResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.asked = append(s.asked, req.Msg.GetLicenseKey())
	s.mu.Unlock()
	return connect.NewResponse(&accountv1.LinkSubscriptionResponse{Subscription: s.state}), nil
}

func TestLinkSubscription_SendsTheKeyAndReturnsTheSubscription(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.state = &accountv1.GetSubscriptionResponse{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, PeriodEndAt: 1_700_000_000, Plan: "plus", QuotaBytes: 100 << 30,
	}

	got, err := newSubscriptionClient(address).LinkSubscription(t.Context(), "abcde-fghij")
	if err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if !slices.Equal(stub.asked, []string{"abcde-fghij"}) {
		t.Errorf("keys asked = %v, want the key as typed", stub.asked)
	}
	if got.Phase != accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE || got.PlanID != "plus" {
		t.Errorf("subscription = %+v, want active on the plan plus", got)
	}
}

func TestLinkSubscription_MapsServerFailuresToTheErrorsOfThePackage(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		err  error
		want error
	}{
		"unknown key": {err: connect.NewError(connect.CodeNotFound, errors.New("no")), want: accountprotocol.ErrKeyNotFound},
		"used key":    {err: connect.NewError(connect.CodeAlreadyExists, errors.New("used")), want: accountprotocol.ErrKeyUsed},
		"account subscribed": {
			err:  newDetailedError(t, connect.CodeFailedPrecondition, &accountv1.LinkRefused{Reason: accountv1.LinkRefusal_LINK_REFUSAL_ALREADY_SUBSCRIBED}),
			want: accountprotocol.ErrAlreadySubscribed,
		},
		"payment reversed": {
			err:  newDetailedError(t, connect.CodeFailedPrecondition, &accountv1.LinkRefused{Reason: accountv1.LinkRefusal_LINK_REFUSAL_PAYMENT_REVERSED}),
			want: accountprotocol.ErrPaymentReversed,
		},
		"unimplemented":   {err: connect.NewError(connect.CodeUnimplemented, errors.New("no billing")), want: accountprotocol.ErrBillingUnavailable},
		"unauthenticated": {err: connect.NewError(connect.CodeUnauthenticated, errors.New("no")), want: accountprotocol.ErrUnauthenticated},
		"unavailable":     {err: connect.NewError(connect.CodeUnavailable, errors.New("down")), want: accountprotocol.ErrUnreachable},
	} {
		stub, address := serveSubscriptionStub(t, accountprotocol.Version)
		stub.fail = one.err

		_, err := newSubscriptionClient(address).LinkSubscription(t.Context(), "key")

		if !errors.Is(err, one.want) {
			t.Errorf("LinkSubscription of %s: error = %v, want %v", name, err, one.want)
		}
	}
}

func TestLinkSubscription_ReadsTheWaitOfTheLimit(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.fail = newDetailedError(t, connect.CodeResourceExhausted, &accountv1.RateLimited{RetryAfterSeconds: 90})

	_, err := newSubscriptionClient(address).LinkSubscription(t.Context(), "key")

	var limited accountprotocol.RateLimitedError
	if !errors.As(err, &limited) || limited.RetryAfter != 90*time.Second {
		t.Errorf("error = %v, want RateLimitedError after 90 seconds", err)
	}
}

func TestLinkSubscription_KeepsAnUpdateRequiredApartFromARefusedLink(t *testing.T) {
	t.Parallel()
	_, address := serveSubscriptionStub(t, accountprotocol.Version+1)

	_, err := newSubscriptionClient(address).LinkSubscription(t.Context(), "key")

	if !errors.Is(err, accountprotocol.ErrUpdateRequired) || errors.Is(err, accountprotocol.ErrAlreadySubscribed) {
		t.Errorf("error = %v, want ErrUpdateRequired only", err)
	}
}

func TestSubscriptionClient_SendsTheRequestIDOfTheActionWithEachChange(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.checkout = "https://pay.example/checkout/1"
	stub.state = &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "pro"}
	client := newSubscriptionClient(address)

	if _, err := client.CreateCheckout(t.Context(), "plus", "checkout-of-plus"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.ChangePlan(t.Context(), "pro", "change-to-pro"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.UnlinkSubscription(t.Context(), "leave-the-family"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.ResumeSubscription(t.Context(), "renew-again"); err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if want := []string{"checkout-of-plus", "change-to-pro", "leave-the-family", "renew-again"}; !slices.Equal(stub.actions, want) {
		t.Errorf("request ids = %v, want %v", stub.actions, want)
	}
}

func TestSubscriptionClient_RefusesAMalformedRequestIDWithoutACall(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	client := newSubscriptionClient(address)

	_, checkoutErr := client.CreateCheckout(t.Context(), "plus", "")
	_, changeErr := client.ChangePlan(t.Context(), "pro", "two words")
	_, unlinkErr := client.UnlinkSubscription(t.Context(), "")
	_, resumeErr := client.ResumeSubscription(t.Context(), "")

	for _, err := range []error{checkoutErr, changeErr, unlinkErr, resumeErr} {
		if !errors.Is(err, accountprotocol.ErrInvalidRequestID) {
			t.Errorf("error = %v, want ErrInvalidRequestID", err)
		}
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.headers) != 0 {
		t.Errorf("the server saw %d requests, want none", len(stub.headers))
	}
}

func newDetailedError(tb testing.TB, code connect.Code, detail proto.Message) error {
	tb.Helper()
	failure := connect.NewError(code, errors.New("refused"))
	added, err := connect.NewErrorDetail(detail)
	if err != nil {
		tb.Fatal(err)
	}
	failure.AddDetail(added)
	return failure
}

func TestGetSubscription_ReadsTheStoreAndTheFailedPayment(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.state = &accountv1.GetSubscriptionResponse{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY,
		Store: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY, IsPaymentFailed: true,
	}

	got, err := newSubscriptionClient(address).GetSubscription(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got.Store != accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY || !got.IsPaymentFailed {
		t.Errorf("store %v and failed payment %v, want Google Play and true", got.Store, got.IsPaymentFailed)
	}
}

func TestListPlans_ReadsTheProductsOfTheStores(t *testing.T) {
	t.Parallel()
	stub, address := serveSubscriptionStub(t, accountprotocol.Version)
	stub.plans = []*accountv1.Plan{
		{Id: "plus", StoreProducts: []*accountv1.StoreProduct{
			{Store: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY, ProductId: "plus", BasePlanId: "monthly"},
		}},
		{Id: "max"},
	}

	got, err := newSubscriptionClient(address).ListPlans(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	want := []accountprotocol.Plan{
		{ID: "plus", StoreProducts: []accountprotocol.StoreProduct{
			{Store: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY, ProductID: "plus", BasePlanID: "monthly"},
		}},
		{ID: "max"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plans = %+v, want %+v", got, want)
	}
}
