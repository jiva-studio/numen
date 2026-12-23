package subscription

import (
	"context"

	domain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

// PrepareStorePurchase asks the server for the id of a purchase in an app store. Buying a plan chooses the account server
// on this device.
type PrepareStorePurchase struct {
	purchases ports.StorePurchases
	choose    Chooser
}

// NewPrepareStorePurchase returns the use case over the purchases of the server and the choice, which is optional.
func NewPrepareStorePurchase(purchases ports.StorePurchases, choose Chooser) *PrepareStorePurchase {
	return &PrepareStorePurchase{purchases: purchases, choose: choose}
}

// Execute returns the id the app gives to the store with a purchase of the plan. An account whose subscription is not over
// gets domain.ErrAlreadySubscribed.
func (u *PrepareStorePurchase) Execute(ctx context.Context, plan string, store domain.Store) (string, error) {
	if err := choose(ctx, u.choose); err != nil {
		return "", err
	}
	return u.purchases.PrepareStorePurchase(ctx, plan, store)
}

// ReportStorePurchase reports a paid purchase to the server. It records no choice: the app reports by itself, and only
// the person chooses the account server.
type ReportStorePurchase struct{ purchases ports.StorePurchases }

// NewReportStorePurchase returns the use case over the purchases of the server.
func NewReportStorePurchase(purchases ports.StorePurchases) *ReportStorePurchase {
	return &ReportStorePurchase{purchases: purchases}
}

// Execute returns the subscription of the account after the report. The refusals of the server are returned as it sent
// them: domain.ErrAlreadySubscribed, ErrPurchaseOfOtherAccount, ErrPurchaseEnded and ErrUnknownPurchase.
func (u *ReportStorePurchase) Execute(ctx context.Context, store domain.Store, purchaseToken string) (domain.State, error) {
	return u.purchases.ReportStorePurchase(ctx, store, purchaseToken)
}
