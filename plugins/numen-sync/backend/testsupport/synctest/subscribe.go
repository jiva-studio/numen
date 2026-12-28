package synctest

import (
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/accountsession"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

const (
	subscribePeriod  = 30 * 24 * time.Hour
	subscribeTimeout = 20 * time.Second
	subscribePoll    = 200 * time.Millisecond
	day              = 24 * time.Hour
)

// Subscribe buys the plan for the account of this computer through the payment stand-in of the stack, as a person does: the computer creates a checkout under a session of Numen Account, the
// control API of the stand-in pays it and the server takes the signed webhook. It returns when the server reports the subscription as active.
func (c *Computer) Subscribe(t *testing.T, stack *stacktest.Stack, plan string) {
	t.Helper()
	c.subscribeEnding(t, stack, plan, c.Clock.Now().Add(subscribePeriod), accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE)
}

// SetPhase buys the default plan with a period that ends so far back that the server finds the account in the phase: "active", "grace", "read_only" or "deleted".
// The phase "none" buys nothing. An account that holds a subscription that is not over cannot be moved by a second call.
func (c *Computer) SetPhase(t *testing.T, phase string) {
	t.Helper()
	now := c.Clock.Now()
	switch phase {
	case "none":
	case "active":
		c.subscribeEnding(t, c.Server.Stack, DefaultPlan, now.Add(subscribePeriod), accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE)
	case "grace":
		c.subscribeEnding(t, c.Server.Stack, DefaultPlan, now.Add(-day), accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_GRACE)
	case "read_only":
		c.subscribeEnding(t, c.Server.Stack, DefaultPlan, now.Add(-8*day), accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY)
	case "deleted":
		c.subscribeEnding(t, c.Server.Stack, DefaultPlan, now.Add(-61*day), accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_DELETED)
	default:
		t.Fatalf("unknown phase %q", phase)
	}
}

func (c *Computer) subscribeEnding(t *testing.T, stack *stacktest.Stack, plan string, periodEnd time.Time, want accountv1.SubscriptionPhase) {
	t.Helper()
	if stack.PaymentURL == "" {
		t.Fatalf("no payment stand-in: set %s to the control API of the stack", stacktest.EnvPaymentURL)
	}
	token, err := accountsession.SignIn(t.Context(), c.Account, c.Fake, c.Server.AccountURL, c.NewHTTP(), c.Clock.Now)
	if err != nil {
		t.Fatalf("sign in as Numen Account: %v", err)
	}
	client := accountclient.NewSubscriptionClient(c.Server.AccountURL, c.NewHTTP(), func() string { return token })
	address, err := createCheckout(t, client, plan)
	if err != nil {
		t.Fatalf("create a checkout for %s: %v", plan, err)
	}
	CompleteCheckout(t, stack, address, periodEnd)

	deadline := stacktest.GetNow().Add(subscribeTimeout)
	ticker := time.NewTicker(subscribePoll)
	defer ticker.Stop()
	for ; ; <-ticker.C {
		got, err := client.GetSubscription(t.Context())
		if err == nil && got.Phase == want && got.PlanID == plan {
			return
		}
		if stacktest.GetNow().After(deadline) || t.Context().Err() != nil {
			t.Fatalf("the subscription to %s is not in the phase %v after %s: phase %v, error %v", plan, want, subscribeTimeout, got.Phase, err)
		}
	}
}

func CompleteCheckout(t *testing.T, stack *stacktest.Stack, address string, periodEnd time.Time) {
	t.Helper()
	parsed, err := url.Parse(address)
	if err != nil || parsed.Path != "/pay" || parsed.Query().Get("_ptxn") == "" {
		t.Fatalf("the checkout address %q is no /pay?_ptxn=<id> page", address)
	}
	completeCheckout(t, stack.PaymentURL, parsed.Query().Get("_ptxn"), periodEnd)
}

func completeCheckout(t *testing.T, control, checkout string, periodEnd time.Time) {
	t.Helper()
	target := fmt.Sprintf("%s/pay?checkout=%s&period_end=%s", strings.TrimSuffix(control, "/"), url.QueryEscape(checkout), strconv.FormatInt(periodEnd.Unix(), 10))
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("pay the checkout: %v", err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Errorf("close the answer of the control API: %v", err)
		}
	}()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<10))
	if err != nil {
		t.Fatalf("read the answer of the control API: %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("the control API of the stand-in answered %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
}

func createCheckout(t *testing.T, client *accountclient.SubscriptionClient, plan string) (string, error) {
	t.Helper()
	ticker := time.NewTicker(subscribePoll)
	defer ticker.Stop()
	for deadline, action := stacktest.GetNow().Add(subscribeTimeout), rand.Text(); ; <-ticker.C {
		address, err := client.CreateCheckout(t.Context(), plan, action)
		if !wiretest.IsResourceExhausted(err) || stacktest.GetNow().After(deadline) || t.Context().Err() != nil {
			return address, err
		}
	}
}
