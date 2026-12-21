package subscription_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	serveradapter "github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
)

// failingChooser cannot record the choice of the account server.
type failingChooser struct{ err error }

func (c failingChooser) Execute(context.Context) error { return c.err }

// countedServer counts the calls that reach the server.
type countedServer struct {
	server
	calls *int
}

func (s countedServer) CreateCheckout(ctx context.Context, plan, requestID string) (string, error) {
	*s.calls++
	return s.server.CreateCheckout(ctx, plan, requestID)
}

func (s countedServer) ListPlans(ctx context.Context) ([]accountprotocol.Plan, error) {
	*s.calls++
	return s.server.ListPlans(ctx)
}

func (s countedServer) LinkSubscription(ctx context.Context, licenseKey string) (accountprotocol.Subscription, error) {
	*s.calls++
	return s.server.LinkSubscription(ctx, licenseKey)
}

func TestEveryChoosingUseCaseAsksNoServerWhenTheChoiceCannotBeRecorded(t *testing.T) {
	readOnly := errors.New("the data folder is read-only")
	calls := 0
	remote := countedServer{server: server{checkout: "https://pay.example/checkout/abc"}, calls: &calls}
	chooser := failingChooser{err: readOnly}
	deps := subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(remote), Choose: chooser}

	_, checkoutErr := subscription.NewCreateCheckout(remote, chooser).Execute(t.Context(), "plus", "buy-plus")
	_, listErr := subscription.NewListPlans(deps).Execute(t.Context())
	_, linkErr := subscription.NewLinkSubscription(deps).Execute(t.Context(), "abcde-fghij")

	for name, err := range map[string]error{"CreateCheckout": checkoutErr, "ListPlans": listErr, "LinkSubscription": linkErr} {
		if !errors.Is(err, readOnly) {
			t.Errorf("%s = %v, want the failure of the choice", name, err)
		}
	}
	if calls != 0 {
		t.Errorf("the server got %d calls, want none", calls)
	}
}
