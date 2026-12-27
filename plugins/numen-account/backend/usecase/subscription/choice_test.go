package subscription_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
)

// failingChooser cannot record the choice of the account server.
type failingChooser struct{ err error }

func (c failingChooser) Execute(context.Context) error { return c.err }

func TestEveryChoosingUseCaseAsksNoServerWhenTheChoiceCannotBeRecorded(t *testing.T) {
	readOnly := errors.New("the data folder is read-only")
	remote := &accountServer{address: "https://pay.example/checkout/abc"}
	chooser := failingChooser{err: readOnly}
	deps := subscription.Deps{Subscriptions: remote, Choose: chooser}

	_, checkoutErr := subscription.NewCreateCheckout(remote, chooser).Execute(t.Context(), "plus", "buy-plus")
	_, listErr := subscription.NewListPlans(deps).Execute(t.Context())
	_, linkErr := subscription.NewLinkSubscription(deps).Execute(t.Context(), "abcde-fghij")

	for name, err := range map[string]error{"CreateCheckout": checkoutErr, "ListPlans": listErr, "LinkSubscription": linkErr} {
		if !errors.Is(err, readOnly) {
			t.Errorf("%s = %v, want the failure of the choice", name, err)
		}
	}
	if len(remote.calls) != 0 {
		t.Errorf("the server got the calls %q, want none", remote.calls)
	}
}
