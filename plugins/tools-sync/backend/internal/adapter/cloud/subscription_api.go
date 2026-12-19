package cloud

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
)

// SubscriptionAPI is the subscription of the account on the sign-in server.
type SubscriptionAPI struct {
	session      credentials
	subscription *accountclient.SubscriptionClient
	snapshot     subscriptionReads
}

// NewSubscriptionAPI returns the subscription at the sign-in address of the config.
func NewSubscriptionAPI(cfg Config) *SubscriptionAPI {
	return &SubscriptionAPI{session: newCredentials(cfg), subscription: accountclient.NewSubscriptionClient(cfg.SignInAddress, cfg.getRPC(), cfg.Token), snapshot: nil}
}

// UseSnapshot keeps the subscription in the snapshot between its reads; a call that changes it drops it.
func (c *SubscriptionAPI) UseSnapshot(snapshot *Snapshot) { c.snapshot = snapshot }

func (c *SubscriptionAPI) dropSubscription() {
	if c.snapshot != nil {
		c.snapshot.dropSubscription()
	}
}

func (c *SubscriptionAPI) GetSubscription(ctx context.Context) (accountprotocol.Subscription, error) {
	fetch := func() (accountprotocol.Subscription, error) {
		return call(ctx, c.session, func() (accountprotocol.Subscription, error) { return c.subscription.GetSubscription(ctx) })
	}
	if c.snapshot == nil {
		return fetch()
	}
	return c.snapshot.readSubscription(ctx, fetch)
}

// CreateCheckout returns the address of a payment page for the plan.
func (c *SubscriptionAPI) CreateCheckout(ctx context.Context, plan, requestID string) (string, error) {
	return call(ctx, c.session, func() (string, error) { return c.subscription.CreateCheckout(ctx, plan, requestID) })
}

// ListPlans returns the plans the server sells, ascending by quota.
func (c *SubscriptionAPI) ListPlans(ctx context.Context) ([]accountprotocol.Plan, error) {
	return call(ctx, c.session, func() ([]accountprotocol.Plan, error) { return c.subscription.ListPlans(ctx) })
}

// ChangePlan moves the active subscription to the plan and returns the subscription after the change.
func (c *SubscriptionAPI) ChangePlan(ctx context.Context, plan, requestID string) (accountprotocol.Subscription, error) {
	defer c.dropSubscription()
	return call(ctx, c.session, func() (accountprotocol.Subscription, error) { return c.subscription.ChangePlan(ctx, plan, requestID) })
}

// CreatePortalSession returns the address of the page where the person manages the subscription.
func (c *SubscriptionAPI) CreatePortalSession(ctx context.Context) (string, error) {
	return call(ctx, c.session, func() (string, error) { return c.subscription.CreatePortalSession(ctx) })
}

// UnlinkSubscription releases the subscription the account was given and returns the subscription of the account.
func (c *SubscriptionAPI) UnlinkSubscription(ctx context.Context, requestID string) (accountprotocol.Subscription, error) {
	defer c.dropSubscription()
	return call(ctx, c.session, func() (accountprotocol.Subscription, error) { return c.subscription.UnlinkSubscription(ctx, requestID) })
}

// ResumeSubscription takes back the cancellation of the subscription and returns the subscription of the account.
func (c *SubscriptionAPI) ResumeSubscription(ctx context.Context, requestID string) (accountprotocol.Subscription, error) {
	defer c.dropSubscription()
	return call(ctx, c.session, func() (accountprotocol.Subscription, error) { return c.subscription.ResumeSubscription(ctx, requestID) })
}

// LinkSubscription gives the subscription of the license key to the account and returns the subscription of the account.
func (c *SubscriptionAPI) LinkSubscription(ctx context.Context, licenseKey string) (accountprotocol.Subscription, error) {
	defer c.dropSubscription()
	return call(ctx, c.session, func() (accountprotocol.Subscription, error) { return c.subscription.LinkSubscription(ctx, licenseKey) })
}
