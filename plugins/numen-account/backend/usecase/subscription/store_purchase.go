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

// ReportStorePurchase reports a paid purchase to the server. Reporting chooses the account server on this device: the
// person chose it with the payment, and an app installed again does not know that choice.
type ReportStorePurchase struct {
	purchases ports.StorePurchases
	choose    Chooser
}

// NewReportStorePurchase returns the use case over the purchases of the server and the choice, which is optional.
func NewReportStorePurchase(purchases ports.StorePurchases, choose Chooser) *ReportStorePurchase {
	return &ReportStorePurchase{purchases: purchases, choose: choose}
}

// Execute returns the subscription of the account after the report. The refusals of the server are returned as it sent
// them: domain.ErrAlreadySubscribed, ErrPurchaseOfOtherAccount, ErrPurchaseEnded and ErrUnknownPurchase.
func (u *ReportStorePurchase) Execute(ctx context.Context, store domain.Store, purchaseToken string) (domain.State, error) {
	if err := choose(ctx, u.choose); err != nil {
		return domain.State{}, err
	}
	return u.purchases.ReportStorePurchase(ctx, store, purchaseToken)
}

// RestoreStorePurchase moves the subscription of a purchase to the account. Restoring chooses the account server on this
// device.
type RestoreStorePurchase struct {
	purchases ports.StorePurchases
	choose    Chooser
}

// NewRestoreStorePurchase returns the use case over the purchases of the server and the choice, which is optional.
func NewRestoreStorePurchase(purchases ports.StorePurchases, choose Chooser) *RestoreStorePurchase {
	return &RestoreStorePurchase{purchases: purchases, choose: choose}
}

// Execute returns the subscription of the account after the move. The refusals of the server are returned as it sent
// them: domain.ErrAlreadySubscribed, ErrPurchaseEnded and ErrUnknownPurchase.
func (u *RestoreStorePurchase) Execute(ctx context.Context, store domain.Store, purchaseToken string) (domain.State, error) {
	if err := choose(ctx, u.choose); err != nil {
		return domain.State{}, err
	}
	return u.purchases.RestoreStorePurchase(ctx, store, purchaseToken)
}
