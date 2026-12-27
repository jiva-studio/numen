package core_test

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

// The app was installed again, so nothing on the phone says that its person chose the account server.
func TestAPhoneThatNeverChoseTheAccountServerReportsAPaidPurchase(t *testing.T) {
	server := startAccountStandIn(t, func(mux *http.ServeMux) {
		mux.Handle(accountv1connect.NewSubscriptionServiceHandler(purchaseStub{}))
	})
	dir := t.TempDir()
	writeSettingsFile(t, dir, fmt.Sprintf(`{"v":1,%q:{"server":%q}}`, accountPlugin, server))
	p := startPhone(t, dir, newMemoryKeyVault())
	createIdentity(t, p)

	// The host meets the requirement identity of the account plugin after CreateIdentity answers, so a call before that
	// is refused.
	path := "/" + p.core.GetServiceName("account") + "/ReportStorePurchase"
	purchase := map[string]any{"store": "googlePlay", "purchaseToken": "invented-token"}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	waitFor(ctx, t, "the account plugin to see the identity", func() bool {
		status, body := p.send(t, path, purchase, true)
		return status != http.StatusServiceUnavailable || !strings.Contains(string(body), "requirement_unmet")
	})
	answer := p.ask(t, path, purchase)

	if subscription := asMap(t, answer["subscription"]); subscription["phase"] != "active" || subscription["plan"] != "plus" {
		t.Errorf("ReportStorePurchase answered %v, want the active subscription on the plan plus", answer)
	}
}
