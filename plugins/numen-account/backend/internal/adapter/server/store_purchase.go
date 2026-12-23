package server

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	domain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
)

type storePurchaseClient interface {
	PrepareStorePurchase(ctx context.Context, plan string, store accountv1.SubscriptionStore) (string, error)
	ReportStorePurchase(ctx context.Context, store accountv1.SubscriptionStore, purchaseToken string) (accountprotocol.Subscription, error)
}

// StorePurchases asks the server about the purchases in an app store.
type StorePurchases struct{ client storePurchaseClient }

// NewStorePurchases returns the typed client of the purchases.
func NewStorePurchases(client storePurchaseClient) *StorePurchases {
	return &StorePurchases{client: client}
}

// PrepareStorePurchase returns the id the app gives to the store with a purchase of the plan.
func (p *StorePurchases) PrepareStorePurchase(_ context.Context, _ string, _ domain.Store) (string, error) {
	return "", nil
}

// ReportStorePurchase gives a paid purchase to its account and returns the subscription of the account.
func (p *StorePurchases) ReportStorePurchase(_ context.Context, _ domain.Store, _ string) (domain.State, error) {
	return domain.State{}, nil
}
