package subscription

import "errors"

var (
	// ErrAlreadySubscribed means the account has an active subscription.
	ErrAlreadySubscribed = errors.New("the account has an active subscription")
	// ErrBillingUnavailable means the sync server does not sell subscriptions.
	ErrBillingUnavailable = errors.New("the sync server does not sell subscriptions")
	// ErrNoActiveSubscription means the account has no paid subscription to change.
	ErrNoActiveSubscription = errors.New("the account has no active subscription to change")
	// ErrSamePlan means the account has the requested plan already.
	ErrSamePlan = errors.New("the account has this plan already")
	// ErrUnknownPlan means the server does not sell the requested plan.
	ErrUnknownPlan = errors.New("the sync server sells no such plan")
)
