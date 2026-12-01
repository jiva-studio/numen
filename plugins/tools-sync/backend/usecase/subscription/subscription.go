// Package subscription reads the subscription of the account, asks for a payment page and tells the person, in
// the health items of the plugin, what an ended subscription means for the changes.
package subscription

import (
	"context"

	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the use cases of the subscription need.
type Deps struct {
	Subscriptions ports.Subscriptions
}

// ReadSubscription reads the subscription of the account from the server.
type ReadSubscription struct{ deps Deps }

// NewReadSubscription returns the use case over the dependencies.
func NewReadSubscription(deps Deps) *ReadSubscription { return &ReadSubscription{deps: deps} }

// Execute returns the subscription. A phase this code does not know is an error.
func (u *ReadSubscription) Execute(ctx context.Context) (domain.State, error) {
	return u.deps.Subscriptions.GetSubscription(ctx)
}

// CreateCheckout asks the server for a payment page.
type CreateCheckout struct{ deps Deps }

// NewCreateCheckout returns the use case over the dependencies.
func NewCreateCheckout(deps Deps) *CreateCheckout { return &CreateCheckout{deps: deps} }

// Execute returns the address of the payment page for the plan. An account with an active subscription gets
// domain.ErrAlreadySubscribed.
func (u *CreateCheckout) Execute(ctx context.Context, plan string) (string, error) {
	return u.deps.Subscriptions.CreateCheckout(ctx, plan)
}

// ListPlans asks the server for the plans it sells.
type ListPlans struct{ deps Deps }

// NewListPlans returns the use case over the dependencies.
func NewListPlans(deps Deps) *ListPlans { return &ListPlans{deps: deps} }

// Execute returns the plans in the order of the server, ascending by quota.
func (u *ListPlans) Execute(ctx context.Context) ([]domain.Plan, error) {
	return u.deps.Subscriptions.ListPlans(ctx)
}

// ChangePlan moves the active subscription to another plan.
type ChangePlan struct{ deps Deps }

// NewChangePlan returns the use case over the dependencies.
func NewChangePlan(deps Deps) *ChangePlan { return &ChangePlan{deps: deps} }

// Execute returns the subscription after the change. The refusals of the server are returned as it sent them:
// domain.ErrNoActiveSubscription, ErrSamePlan, ErrUnknownPlan and ErrBillingUnavailable.
func (u *ChangePlan) Execute(ctx context.Context, plan string) (domain.State, error) {
	return u.deps.Subscriptions.ChangePlan(ctx, plan)
}

// ShopDeps are what the use case of the portal needs.
type ShopDeps struct {
	Shop ports.Shop
}

// CreatePortalSession asks the server for the page where the person manages the subscription.
type CreatePortalSession struct{ deps ShopDeps }

// NewCreatePortalSession returns the use case over the dependencies.
func NewCreatePortalSession(deps ShopDeps) *CreatePortalSession {
	return &CreatePortalSession{deps: deps}
}

// Execute returns the address of the portal. An account that never paid by payment gets domain.ErrNoActiveSubscription.
func (u *CreatePortalSession) Execute(ctx context.Context) (string, error) {
	return u.deps.Shop.CreatePortalSession(ctx)
}

// LinkSubscription gives the subscription of a license key to the account.
type LinkSubscription struct{ deps Deps }

// NewLinkSubscription returns the use case over the dependencies.
func NewLinkSubscription(deps Deps) *LinkSubscription { return &LinkSubscription{deps: deps} }

// Execute returns the subscription of the account after the link. The refusals of the server are returned as it sent
// them: domain.ErrNoSuchKey, ErrKeyUsed, ErrAlreadySubscribed, ErrPaymentReversed, KeyRateLimitedError and
// ErrBillingUnavailable.
func (u *LinkSubscription) Execute(ctx context.Context, licenseKey string) (domain.State, error) {
	return u.deps.Subscriptions.LinkSubscription(ctx, licenseKey)
}

// UnlinkSubscription releases the subscription the account was given.
type UnlinkSubscription struct{ deps Deps }

// NewUnlinkSubscription returns the use case over the dependencies.
func NewUnlinkSubscription(deps Deps) *UnlinkSubscription { return &UnlinkSubscription{deps: deps} }

// Execute returns the subscription of the account after the release. The server refuses an account that holds no such subscription.
func (u *UnlinkSubscription) Execute(ctx context.Context) (domain.State, error) {
	return u.deps.Subscriptions.UnlinkSubscription(ctx)
}
