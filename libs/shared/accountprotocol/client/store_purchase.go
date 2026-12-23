package client

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

// PrepareStorePurchase asks whether the account of the session may buy the plan in the store and returns the id the app
// gives to the store with the purchase. The refusals are those of accountprotocol.ReadStorePurchaseError. An answer without
// an id is an error.
func (c *SubscriptionClient) PrepareStorePurchase(ctx context.Context, plan string, store accountv1.SubscriptionStore) (string, error) {
	response, err := c.rpc.PrepareStorePurchase(ctx, connect.NewRequest(&accountv1.PrepareStorePurchaseRequest{Plan: plan, Store: store}))
	if err != nil {
		return "", accountprotocol.ReadStorePurchaseError(err)
	}
	purchaserID := response.Msg.GetPurchaserId()
	if purchaserID == "" {
		return "", errors.New("the account server sent no purchaser id")
	}
	return purchaserID, nil
}

// ReportStorePurchase gives the subscription of a paid purchase to its account and returns the subscription of the account
// of the session. The refusals are those of accountprotocol.ReadStorePurchaseError.
func (c *SubscriptionClient) ReportStorePurchase(
	ctx context.Context, store accountv1.SubscriptionStore, purchaseToken string,
) (accountprotocol.Subscription, error) {
	response, err := c.rpc.ReportStorePurchase(ctx, connect.NewRequest(&accountv1.ReportStorePurchaseRequest{Store: store, PurchaseToken: purchaseToken}))
	if err != nil {
		return accountprotocol.Subscription{}, accountprotocol.ReadStorePurchaseError(err)
	}
	return readSubscription(response.Msg.GetSubscription())
}

// RestoreStorePurchase moves the subscription of a purchase to the account of the session, also from another account, and
// returns the subscription of the account. The refusals are those of accountprotocol.ReadStorePurchaseError without
// ErrPurchaseOfOtherAccount.
func (c *SubscriptionClient) RestoreStorePurchase(
	ctx context.Context, store accountv1.SubscriptionStore, purchaseToken string,
) (accountprotocol.Subscription, error) {
	response, err := c.rpc.RestoreStorePurchase(ctx, connect.NewRequest(&accountv1.RestoreStorePurchaseRequest{Store: store, PurchaseToken: purchaseToken}))
	if err != nil {
		return accountprotocol.Subscription{}, accountprotocol.ReadStorePurchaseError(err)
	}
	return readSubscription(response.Msg.GetSubscription())
}
