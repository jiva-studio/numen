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
	RestoreStorePurchase(ctx context.Context, store accountv1.SubscriptionStore, purchaseToken string) (accountprotocol.Subscription, error)
}

// StorePurchases asks the server about the purchases in an app store.
type StorePurchases struct{ client storePurchaseClient }

// NewStorePurchases returns the typed client of the purchases.
func NewStorePurchases(client storePurchaseClient) *StorePurchases {
	return &StorePurchases{client: client}
}

// PrepareStorePurchase returns the id the app gives to the store with a purchase of the plan.
func (p *StorePurchases) PrepareStorePurchase(ctx context.Context, plan string, store domain.Store) (string, error) {
	return p.client.PrepareStorePurchase(ctx, plan, getWireStore(store))
}

// ReportStorePurchase gives a paid purchase to its account and returns the subscription of the account.
func (p *StorePurchases) ReportStorePurchase(ctx context.Context, store domain.Store, purchaseToken string) (domain.State, error) {
	read, err := p.client.ReportStorePurchase(ctx, getWireStore(store), purchaseToken)
	if err != nil {
		return domain.State{}, err
	}
	return getState(read)
}

func getWireStore(store domain.Store) accountv1.SubscriptionStore {
	switch store {
	case domain.StoreWebsite:
		return accountv1.SubscriptionStore_SUBSCRIPTION_STORE_WEBSITE
	case domain.StoreGooglePlay:
		return accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY
	case domain.StoreAppStore:
		return accountv1.SubscriptionStore_SUBSCRIPTION_STORE_APP_STORE
	case domain.StoreNone, domain.StoreOther:
	}
	return accountv1.SubscriptionStore_SUBSCRIPTION_STORE_UNSPECIFIED
}

// RestoreStorePurchase moves the subscription of a purchase to the account and returns the subscription of the account.
func (p *StorePurchases) RestoreStorePurchase(ctx context.Context, store domain.Store, purchaseToken string) (domain.State, error) {
	read, err := p.client.RestoreStorePurchase(ctx, getWireStore(store), purchaseToken)
	if err != nil {
		return domain.State{}, err
	}
	return getState(read)
}
