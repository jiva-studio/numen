package accountprotocol

import (
	"errors"
	"fmt"
	"time"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

var (
	// ErrUpdateRequired means the server needs another protocol version than the client has.
	ErrUpdateRequired = errors.New("the server needs another version of Numen")
	// ErrAudienceMismatch means the challenge names another server than the one the client dialed.
	ErrAudienceMismatch = errors.New("the challenge names another server")
	// ErrChallengeOutOfRange means the challenge expires too far from the clock of the client.
	ErrChallengeOutOfRange = errors.New("the challenge expires too far from the clock of this device")
	// ErrMalformedChallenge means the id or the nonce of the challenge has the wrong size.
	ErrMalformedChallenge = errors.New("the challenge is malformed")
	// ErrWriteNotAllowed means the server refused a write, for example because the sign-in of the session may not make it.
	ErrWriteNotAllowed = errors.New("the account server does not allow this write")
	// ErrNoDevice means the stored chain does not list the device as active.
	ErrNoDevice = errors.New("the account has no such active device")
	// ErrOwnDevice means the call names the device of the session, which it may not.
	ErrOwnDevice = errors.New("the call names the device of the session")
	// ErrAlreadySubscribed means the account has an active subscription, so there is nothing to buy.
	ErrAlreadySubscribed = errors.New("the account has an active subscription")
	// ErrBillingUnavailable means the account server does not sell subscriptions.
	ErrBillingUnavailable = errors.New("the account server does not sell subscriptions")
	// ErrNoActiveSubscription means a plan change was asked for an account without an active subscription bought by payment.
	ErrNoActiveSubscription = errors.New("the account has no active subscription to change")
	// ErrSamePlan means the account has the plan asked for already.
	ErrSamePlan = errors.New("the account has this plan already")
	// ErrUnknownPlan means the server sells no plan with this id.
	ErrUnknownPlan = errors.New("the account server sells no such plan")
	// ErrKeyNotFound means the server knows no subscription with this license key.
	ErrKeyNotFound = errors.New("the account server knows no such license key")
	// ErrKeyUsed means another account uses the license key.
	ErrKeyUsed = errors.New("the license key is used by another account")
	// ErrPaymentReversed means the payment of the subscription of the key was refunded or disputed.
	ErrPaymentReversed = errors.New("the payment of the subscription was refunded")
	// ErrPurchaseOfOtherAccount means the purchase belongs to another account, from which only the person moves it.
	ErrPurchaseOfOtherAccount = errors.New("the purchase belongs to another account")
	// ErrPurchaseEnded means the subscription of the purchase is over, refunded or revoked.
	ErrPurchaseEnded = errors.New("the subscription of the purchase is over")
	// ErrUnknownPurchase means the app store knows no such purchase, or it is not paid.
	ErrUnknownPurchase = errors.New("the app store knows no such paid purchase")
)

// AccountRestrictedError means the operator restricted the account: it can read and cannot write, whatever its
// subscription says. ReasonCode is the code of the operator for the cause.
type AccountRestrictedError struct {
	Kind       accountv1.AccountRestrictionKind
	ReasonCode string
	cause      error
}

func (e AccountRestrictedError) Error() string {
	return fmt.Sprintf("the account is restricted: %s: %s", e.Kind, e.ReasonCode)
}

func (e AccountRestrictedError) Unwrap() error { return e.cause }

// refusalError reads as its sentinel and keeps the Connect error of the server, so connect.CodeOf still answers.
type refusalError struct {
	sentinel error
	cause    error
}

func (r refusalError) Error() string { return r.sentinel.Error() }

func (r refusalError) Unwrap() []error { return []error{r.sentinel, r.cause} }

// NewLinkRefusal returns an error that reads as the sentinel and keeps the Connect error of the relay.
func NewLinkRefusal(sentinel error, cause error) error {
	return refusalError{sentinel: sentinel, cause: cause}
}

// RateLimitedError means the server refused a call for now to keep its limits. RetryAfter is how long to wait. It unwraps to the
// Connect error of the refusal.
type RateLimitedError struct {
	RetryAfter time.Duration
	cause      error
}

func (e RateLimitedError) Error() string {
	return fmt.Sprintf("the server limits the calls for %s", e.RetryAfter)
}

func (e RateLimitedError) Unwrap() error { return e.cause }
