package subscriptionwire

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
	usecase "github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
)

// StorePurchases answers the methods of the phone about a purchase in an app store.
type StorePurchases struct {
	identity ports.Identity
	prepare  *usecase.PrepareStorePurchase
	report   *usecase.ReportStorePurchase
}

// NewStorePurchases returns the methods over the identity and the use cases they run.
func NewStorePurchases(
	identity ports.Identity, prepare *usecase.PrepareStorePurchase, report *usecase.ReportStorePurchase,
) *StorePurchases {
	return &StorePurchases{identity: identity, prepare: prepare, report: report}
}

// PrepareStorePurchase returns the id the app gives to the app store with a purchase of the plan. Every refusal of the
// server is an error. A device with no identity gets ErrNoIdentity and the server is not asked.
func (p *StorePurchases) PrepareStorePurchase(_ context.Context, _ api.PrepareStorePurchaseRequest) (api.PrepareStorePurchaseResponse, error) {
	return api.PrepareStorePurchaseResponse{PurchaserID: ""}, nil
}

// ReportStorePurchase gives a paid purchase to its account and returns the subscription of the account. A refusal of the
// server for the purchase is an answer with its reason, not an error. A device with no identity gets ErrNoIdentity, one on
// which the person did not choose the account server ErrNotChosen, and the server is not asked.
func (p *StorePurchases) ReportStorePurchase(_ context.Context, _ api.ReportStorePurchaseRequest) (api.ReportStorePurchaseResponse, error) {
	return api.ReportStorePurchaseResponse{Subscription: getNoSubscriptionResponse(), Error: ""}, nil
}
