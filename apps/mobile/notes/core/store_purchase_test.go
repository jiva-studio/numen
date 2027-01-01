package core_test

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/libs/shared/identity"
)

const accountPlugin = "md.numen.account"

// purchaseStub is the subscription service of an account server that gives every reported purchase to its account.
type purchaseStub struct {
	accountv1connect.UnimplementedSubscriptionServiceHandler
}

type planCatalog struct {
	accountv1connect.UnimplementedSubscriptionServiceHandler
	publicReads  atomic.Int32
	accountReads atomic.Int32
}

func (c *planCatalog) ListPlans(
	_ context.Context, request *connect.Request[accountv1.ListPlansRequest],
) (*connect.Response[accountv1.ListPlansResponse], error) {
	switch request.Header().Get("Authorization") {
	case "":
		c.publicReads.Add(1)
	case "Bearer account-session":
		c.accountReads.Add(1)
	default:
		return nil, connect.NewError(connect.CodeUnauthenticated, fmt.Errorf("unexpected bearer"))
	}
	return connect.NewResponse(&accountv1.ListPlansResponse{Plans: []*accountv1.Plan{{Id: "plus", Name: "Plus"}}}), nil
}

func (purchaseStub) ReportStorePurchase(
	context.Context, *connect.Request[accountv1.ReportStorePurchaseRequest],
) (*connect.Response[accountv1.ReportStorePurchaseResponse], error) {
	return connect.NewResponse(&accountv1.ReportStorePurchaseResponse{Subscription: &accountv1.GetSubscriptionResponse{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "plus", Store: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY,
	}}), nil
}

func startAccountStandIn(t *testing.T, mount func(mux *http.ServeMux)) string {
	t.Helper()
	signIn := signintest.NewServer(t, container.GetClock(container.NewResources()).Now, func(deviceSignKey, message, signature []byte) bool {
		return len(signature) == ed25519.SignatureSize &&
			identity.VerifyForPlugin(deviceSignKey, accountPlugin, message, [ed25519.SignatureSize]byte(signature))
	}, "account-session")
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewSignInServiceHandler(signIn))
	mount(mux)
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	signIn.URL = web.URL
	return web.URL
}

func TestThePhoneReadsPlansBeforeCreatingAnIdentity(t *testing.T) {
	catalog := &planCatalog{}
	server := startAccountStandIn(t, func(mux *http.ServeMux) {
		mux.Handle(accountv1connect.NewSubscriptionServiceHandler(catalog))
	})
	dir := t.TempDir()
	writeSettingsFile(t, dir, fmt.Sprintf(`{"v":1,%q:{"server":%q}}`, accountPlugin, server))
	p := startPhone(t, dir, newMemoryKeyVault())
	path := "/" + p.core.GetServiceName("account") + "/"
	plans := p.ask(t, path+"ListPlans", map[string]any{})
	if len(asList(t, plans["plans"])) != 1 || catalog.publicReads.Load() != 1 || p.getAccountFingerprint(t) != "" {
		t.Fatalf("reading the plans gave %v, want the public catalog and no identity", plans)
	}

	p.ask(t, path+"GetOrCreateIdentity", map[string]any{})
	if p.getAccountFingerprint(t) == "" {
		t.Fatal("the phone has no identity after GetOrCreateIdentity")
	}
	if catalog.accountReads.Load() != 0 {
		t.Fatal("the phone asked for the plans on its own")
	}
	p.ask(t, path+"ListPlans", map[string]any{})
	if catalog.accountReads.Load() != 1 {
		t.Error("the phone did not ask for the plans with its session")
	}
}

// The app was installed again, so nothing on the phone says that its person chose the account server.
func TestAPhoneThatNeverChoseTheAccountServerReportsAPaidPurchase(t *testing.T) {
	server := startAccountStandIn(t, func(mux *http.ServeMux) {
		mux.Handle(accountv1connect.NewSubscriptionServiceHandler(purchaseStub{}))
	})
	dir := t.TempDir()
	writeSettingsFile(t, dir, fmt.Sprintf(`{"v":1,%q:{"server":%q}}`, accountPlugin, server))
	p := startPhone(t, dir, newMemoryKeyVault())
	createIdentity(t, p)

	path := "/" + p.core.GetServiceName("account") + "/ReportStorePurchase"
	purchase := map[string]any{"store": "googlePlay", "purchaseToken": "invented-token"}
	answer := p.ask(t, path, purchase)

	if subscription := asMap(t, answer["subscription"]); subscription["phase"] != "active" || subscription["plan"] != "plus" {
		t.Errorf("ReportStorePurchase answered %v, want the active subscription on the plan plus", answer)
	}
}
