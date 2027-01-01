package server

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

// SubscriptionAPI is the subscription of the account of the session on the server.
type SubscriptionAPI struct{ account *Account }

// NewSubscriptionAPI returns the subscription of the account of the server, signed in through sessions.
func NewSubscriptionAPI(server *Server, sessions Sessions) *SubscriptionAPI {
	return &SubscriptionAPI{account: NewAccount(server, sessions)}
}

func callSubscription[T any](ctx context.Context, api *SubscriptionAPI, do func(client *accountclient.SubscriptionClient) (T, error)) (T, error) {
	return call(ctx, api.account, func(token func() string, address string) (T, error) {
		return do(accountclient.NewSubscriptionClient(address, api.account.server.getRPC(), token))
	})
}

// GetSubscription signs in again once when the server refuses the session.
func (c *SubscriptionAPI) GetSubscription(ctx context.Context) (accountprotocol.Subscription, error) {
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) (accountprotocol.Subscription, error) {
		return client.GetSubscription(ctx)
	})
}

// CreateCheckout returns the address of a payment page for the plan.
func (c *SubscriptionAPI) CreateCheckout(ctx context.Context, plan, requestID string) (string, error) {
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) (string, error) {
		return client.CreateCheckout(ctx, plan, requestID)
	})
}

// ListPlans reads the public catalog without a session or the plans of the signed-in account.
func (c *SubscriptionAPI) ListPlans(ctx context.Context, isPublic bool) ([]accountprotocol.Plan, error) {
	if isPublic {
		address, err := c.account.server.getAddress()
		if err != nil {
			return nil, err
		}
		client := accountclient.NewSubscriptionClient(address, c.account.server.getRPC(), func() string { return "" })
		plans, err := client.ListPlans(ctx)
		return plans, readError(err)
	}
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) ([]accountprotocol.Plan, error) {
		return client.ListPlans(ctx)
	})
}

// ChangePlan moves the active subscription to the plan and returns the subscription after the change.
func (c *SubscriptionAPI) ChangePlan(ctx context.Context, plan, requestID string) (accountprotocol.Subscription, error) {
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) (accountprotocol.Subscription, error) {
		return client.ChangePlan(ctx, plan, requestID)
	})
}

// CreatePortalSession returns the address of the page where the person manages the subscription.
func (c *SubscriptionAPI) CreatePortalSession(ctx context.Context) (string, error) {
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) (string, error) {
		return client.CreatePortalSession(ctx)
	})
}

// LinkSubscription moves the subscription paid with licenseKey onto this account.
func (c *SubscriptionAPI) LinkSubscription(ctx context.Context, licenseKey string) (accountprotocol.Subscription, error) {
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) (accountprotocol.Subscription, error) {
		return client.LinkSubscription(ctx, licenseKey)
	})
}

// UnlinkSubscription releases the subscription the account was given and returns the subscription of the account.
func (c *SubscriptionAPI) UnlinkSubscription(ctx context.Context, requestID string) (accountprotocol.Subscription, error) {
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) (accountprotocol.Subscription, error) {
		return client.UnlinkSubscription(ctx, requestID)
	})
}

// PrepareStorePurchase returns the id the app gives to the app store with a purchase of the plan.
func (c *SubscriptionAPI) PrepareStorePurchase(ctx context.Context, plan string, store accountv1.SubscriptionStore) (string, error) {
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) (string, error) {
		return client.PrepareStorePurchase(ctx, plan, store)
	})
}

// ReportStorePurchase gives a paid purchase to its account and returns the subscription of the account.
func (c *SubscriptionAPI) ReportStorePurchase(ctx context.Context, store accountv1.SubscriptionStore, purchaseToken string) (accountprotocol.Subscription, error) {
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) (accountprotocol.Subscription, error) {
		return client.ReportStorePurchase(ctx, store, purchaseToken)
	})
}

// RestoreStorePurchase also takes the purchase from another account.
func (c *SubscriptionAPI) RestoreStorePurchase(ctx context.Context, store accountv1.SubscriptionStore, purchaseToken string) (accountprotocol.Subscription, error) {
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) (accountprotocol.Subscription, error) {
		return client.RestoreStorePurchase(ctx, store, purchaseToken)
	})
}

// ResumeSubscription takes back the cancellation of the subscription and returns the subscription of the account.
func (c *SubscriptionAPI) ResumeSubscription(ctx context.Context, requestID string) (accountprotocol.Subscription, error) {
	return callSubscription(ctx, c, func(client *accountclient.SubscriptionClient) (accountprotocol.Subscription, error) {
		return client.ResumeSubscription(ctx, requestID)
	})
}
