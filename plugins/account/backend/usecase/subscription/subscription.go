// Package subscription reads the subscription of the account, asks for a payment page, changes the plan and links or
// unlinks a license key. Nothing here turns on another plugin.
package subscription

import (
	"context"

	domain "github.com/jiva-studio/numen/plugins/account/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/account/backend/ports"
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
type CreateCheckout struct{ shop ports.Shop }

// NewCreateCheckout returns the use case over the shop of the server.
func NewCreateCheckout(shop ports.Shop) *CreateCheckout { return &CreateCheckout{shop: shop} }

// Execute returns the address of the payment page for the plan. An account with an active subscription gets
// domain.ErrAlreadySubscribed.
func (u *CreateCheckout) Execute(ctx context.Context, plan, requestID string) (string, error) {
	return u.shop.CreateCheckout(ctx, plan, requestID)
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
func (u *ChangePlan) Execute(ctx context.Context, plan, requestID string) (domain.State, error) {
	return u.deps.Subscriptions.ChangePlan(ctx, plan, requestID)
}

// CreatePortalSession asks the server for the page where the person manages the subscription.
type CreatePortalSession struct{ shop ports.Shop }

// NewCreatePortalSession returns the use case over the shop of the server.
func NewCreatePortalSession(shop ports.Shop) *CreatePortalSession {
	return &CreatePortalSession{shop: shop}
}

// Execute returns the address of the portal. An account that never paid by payment gets domain.ErrNoActiveSubscription.
func (u *CreatePortalSession) Execute(ctx context.Context) (string, error) {
	return u.shop.CreatePortalSession(ctx)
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
func (u *UnlinkSubscription) Execute(ctx context.Context, requestID string) (domain.State, error) {
	return u.deps.Subscriptions.UnlinkSubscription(ctx, requestID)
}

// ResumeSubscription takes back the cancellation of a subscription that does not renew.
type ResumeSubscription struct{ renewals ports.Renewals }

// NewResumeSubscription returns the use case over the renewals of the server.
func NewResumeSubscription(renewals ports.Renewals) *ResumeSubscription {
	return &ResumeSubscription{renewals: renewals}
}

// Execute returns the subscription of the account after the resumption. The server refuses a subscription that is not
// canceled or that the provider has ended already.
func (u *ResumeSubscription) Execute(ctx context.Context, requestID string) (domain.State, error) {
	return u.renewals.ResumeSubscription(ctx, requestID)
}
