package cloud

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
)

// SubscriptionAPI is the subscription of the account on the sign-in server. A session of Sync only reads it: Numen Account
// sells and changes the subscription.
type SubscriptionAPI struct {
	session      credentials
	subscription *accountclient.SubscriptionClient
	snapshot     subscriptionReads
}

// NewSubscriptionAPI returns the subscription at the sign-in address of the config.
func NewSubscriptionAPI(cfg Config) *SubscriptionAPI {
	return &SubscriptionAPI{session: newCredentials(cfg), subscription: accountclient.NewSubscriptionClient(cfg.SignInAddress, cfg.getRPC(), cfg.Token), snapshot: nil}
}

// UseSnapshot keeps the subscription in the snapshot between its reads.
func (c *SubscriptionAPI) UseSnapshot(snapshot *Snapshot) { c.snapshot = snapshot }

func (c *SubscriptionAPI) GetSubscription(ctx context.Context) (accountprotocol.Subscription, error) {
	fetch := func() (accountprotocol.Subscription, error) {
		return call(ctx, c.session, func() (accountprotocol.Subscription, error) { return c.subscription.GetSubscription(ctx) })
	}
	if c.snapshot == nil {
		return fetch()
	}
	return c.snapshot.readSubscription(ctx, fetch)
}
