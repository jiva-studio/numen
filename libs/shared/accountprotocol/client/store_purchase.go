package client

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

// PrepareStorePurchase asks whether the account of the session may buy the plan in the store and returns the id the app
// gives to the store with the purchase. The refusals are those of accountprotocol.ReadStorePurchaseError. An answer without
// an id is an error.
func (c *SubscriptionClient) PrepareStorePurchase(_ context.Context, _ string, _ accountv1.SubscriptionStore) (string, error) {
	return "", nil
}

// ReportStorePurchase gives the subscription of a paid purchase to its account and returns the subscription of the account
// of the session. The refusals are those of accountprotocol.ReadStorePurchaseError.
func (c *SubscriptionClient) ReportStorePurchase(
	_ context.Context, _ accountv1.SubscriptionStore, _ string,
) (accountprotocol.Subscription, error) {
	return accountprotocol.Subscription{}, nil
}
