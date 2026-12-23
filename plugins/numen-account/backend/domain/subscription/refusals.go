package subscription

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrAlreadySubscribed means the account has an active subscription.
	ErrAlreadySubscribed = errors.New("the account has an active subscription")
	// ErrBillingUnavailable means the account server does not sell subscriptions.
	ErrBillingUnavailable = errors.New("the account server does not sell subscriptions")
	// ErrNoActiveSubscription means the account has no paid subscription to change.
	ErrNoActiveSubscription = errors.New("the account has no active subscription to change")
	// ErrSamePlan means the account has the requested plan already.
	ErrSamePlan = errors.New("the account has this plan already")
	// ErrUnknownPlan means the server does not sell the requested plan.
	ErrUnknownPlan = errors.New("the account server sells no such plan")
)

var (
	// ErrNoSuchKey means the server knows no subscription with the license key.
	ErrNoSuchKey = errors.New("the account server knows no such license key")
	// ErrKeyUsed means another account uses the license key.
	ErrKeyUsed = errors.New("the license key is used by another account")
	// ErrPaymentReversed means the payment of the subscription of the key was refunded or disputed.
	ErrPaymentReversed = errors.New("the payment of the subscription was refunded")
)

var (
	// ErrPurchaseOfOtherAccount means the purchase in the app store belongs to another account.
	ErrPurchaseOfOtherAccount = errors.New("the purchase belongs to another account")
	// ErrPurchaseEnded means the subscription of the purchase is over, refunded or revoked.
	ErrPurchaseEnded = errors.New("the subscription of the purchase is over")
	// ErrUnknownPurchase means the app store knows no such purchase, or it is not paid.
	ErrUnknownPurchase = errors.New("the app store knows no such paid purchase")
)

// KeyRateLimitedError means the server refuses license keys of this account for now. RetryAfter is how long to wait.
type KeyRateLimitedError struct {
	RetryAfter time.Duration
	Cause      error
}

func (e KeyRateLimitedError) Error() string {
	return fmt.Sprintf("the account server refuses license keys for %s", e.RetryAfter)
}

func (e KeyRateLimitedError) Unwrap() error { return e.Cause }
