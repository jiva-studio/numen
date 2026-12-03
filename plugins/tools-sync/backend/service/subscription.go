package service

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/subscriptionwire"
)

func newSubscription(deps syncvault.Deps) *subscriptionwire.Subscription {
	billing := subscription.Deps{Subscriptions: deps.Subscriptions}
	return subscriptionwire.New(
		deps.Identity, subscription.NewReadSubscription(billing), subscription.NewListPlans(billing), subscription.NewChangePlan(billing),
		subscription.NewLinkSubscription(billing), subscription.NewUnlinkSubscription(billing),
	)
}

func newPayments(deps syncvault.Deps) *subscriptionwire.Payments {
	shop := subscription.ShopDeps{Shop: deps.Shop}
	return subscriptionwire.NewPayments(deps.Identity, subscription.NewCreateCheckout(shop), subscription.NewCreatePortalSession(shop))
}
