package core_test

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"net/http"
	"net/http/httptest"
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

func (purchaseStub) ReportStorePurchase(
	context.Context, *connect.Request[accountv1.ReportStorePurchaseRequest],
) (*connect.Response[accountv1.ReportStorePurchaseResponse], error) {
	return connect.NewResponse(&accountv1.ReportStorePurchaseResponse{Subscription: &accountv1.GetSubscriptionResponse{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "plus", Store: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY,
	}}), nil
}

func startAccountStandIn(t *testing.T) string {
	t.Helper()
	signIn := signintest.NewServer(t, container.GetClock(container.NewResources()).Now, func(deviceSignKey, message, signature []byte) bool {
		return len(signature) == ed25519.SignatureSize &&
			identity.VerifyForPlugin(deviceSignKey, accountPlugin, message, [ed25519.SignatureSize]byte(signature))
	}, "account-session")
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewSignInServiceHandler(signIn))
	mux.Handle(accountv1connect.NewSubscriptionServiceHandler(purchaseStub{}))
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	signIn.URL = web.URL
	return web.URL
}

// The app was installed again, so nothing on the phone says that its person chose the account server.
func TestAPhoneThatNeverChoseTheAccountServerReportsAPaidPurchase(t *testing.T) {
	dir := t.TempDir()
	writeSettingsFile(t, dir, fmt.Sprintf(`{"v":1,%q:{"server":%q}}`, accountPlugin, startAccountStandIn(t)))
	p := startPhone(t, dir, newMemoryKeyVault())
	createIdentity(t, p)

	answer := p.ask(t, "/"+p.core.GetServiceName("account")+"/ReportStorePurchase", map[string]any{"store": "googlePlay", "purchaseToken": "invented-token"})

	if subscription := asMap(t, answer["subscription"]); subscription["phase"] != "active" || subscription["plan"] != "plus" {
		t.Errorf("ReportStorePurchase answered %v, want the active subscription on the plan plus", answer)
	}
}
