package subscriptionwire

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
	usecase "github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
)

// StorePurchases answers the methods of the phone about a purchase in an app store.
type StorePurchases struct {
	identity ports.Identity
	prepare  *usecase.PrepareStorePurchase
	report   *usecase.ReportStorePurchase
	restore  *usecase.RestoreStorePurchase
}

// NewStorePurchases returns the methods over the identity and the use cases they run.
func NewStorePurchases(
	identity ports.Identity, prepare *usecase.PrepareStorePurchase, report *usecase.ReportStorePurchase, restore *usecase.RestoreStorePurchase,
) *StorePurchases {
	return &StorePurchases{identity: identity, prepare: prepare, report: report, restore: restore}
}

// PrepareStorePurchase returns the id the app gives to the app store with a purchase of the plan. Every refusal of the
// server is an error. A device with no identity gets ErrNoIdentity and the server is not asked.
func (p *StorePurchases) PrepareStorePurchase(ctx context.Context, request api.PrepareStorePurchaseRequest) (api.PrepareStorePurchaseResponse, error) {
	if _, err := p.identity.GetPublicIdentity(ctx); err != nil {
		return api.PrepareStorePurchaseResponse{PurchaserID: ""}, err
	}
	purchaserID, err := p.prepare.Execute(ctx, request.Plan, readStore(request.Store))
	return api.PrepareStorePurchaseResponse{PurchaserID: purchaserID}, err
}

// ReportStorePurchase gives a paid purchase to its account and returns the subscription of the account. A refusal of the
// server for the purchase is an answer with its reason, not an error. A device with no identity gets ErrNoIdentity and the
// server is not asked.
func (p *StorePurchases) ReportStorePurchase(ctx context.Context, request api.ReportStorePurchaseRequest) (api.ReportStorePurchaseResponse, error) {
	none := api.ReportStorePurchaseResponse{Subscription: getNoSubscriptionResponse(), Error: ""}
	if _, err := p.identity.GetPublicIdentity(ctx); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	state, err := p.report.Execute(ctx, readStore(request.Store), request.PurchaseToken)
	if refusal := getStorePurchaseError(err); refusal != "" {
		return api.ReportStorePurchaseResponse{Subscription: getNoSubscriptionResponse(), Error: refusal}, nil
	}
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	return api.ReportStorePurchaseResponse{Subscription: getSubscriptionResponse(state), Error: ""}, nil
}

func readStore(store api.Store) subscription.Store {
	switch store {
	case api.StoreWebsite:
		return subscription.StoreWebsite
	case api.StoreGooglePlay:
		return subscription.StoreGooglePlay
	case api.StoreAppStore:
		return subscription.StoreAppStore
	case api.StoreOther:
	}
	return subscription.StoreOther
}

func getStorePurchaseError(err error) api.StorePurchaseError {
	switch {
	case errors.Is(err, subscription.ErrAlreadySubscribed):
		return api.StorePurchaseErrorAlreadySubscribed
	case errors.Is(err, subscription.ErrPurchaseOfOtherAccount):
		return api.StorePurchaseErrorOtherIdentity
	case errors.Is(err, subscription.ErrPurchaseEnded):
		return api.StorePurchaseErrorEnded
	case errors.Is(err, subscription.ErrUnknownPurchase):
		return api.StorePurchaseErrorUnknownPurchase
	}
	return ""
}

// RestoreStorePurchase moves the subscription of a purchase to the account, also from another identity, and returns the
// subscription of the account. A refusal of the server for the purchase is an answer with its reason, not an error. A
// device with no identity gets ErrNoIdentity and the server is not asked.
func (p *StorePurchases) RestoreStorePurchase(ctx context.Context, request api.RestoreStorePurchaseRequest) (api.RestoreStorePurchaseResponse, error) {
	none := api.RestoreStorePurchaseResponse{Subscription: getNoSubscriptionResponse(), Error: ""}
	if _, err := p.identity.GetPublicIdentity(ctx); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	state, err := p.restore.Execute(ctx, readStore(request.Store), request.PurchaseToken)
	if refusal := getStorePurchaseError(err); refusal != "" && refusal != api.StorePurchaseErrorOtherIdentity {
		return api.RestoreStorePurchaseResponse{Subscription: getNoSubscriptionResponse(), Error: refusal}, nil
	}
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	return api.RestoreStorePurchaseResponse{Subscription: getSubscriptionResponse(state), Error: ""}, nil
}
