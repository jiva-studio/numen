package server

import (
	"errors"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
)

// refusal reads as its kind and keeps the error of the protocol, which holds the answer of the server.
type refusal struct {
	error
	kind error
}

func (r refusal) Is(target error) bool { return target == r.kind }

func (r refusal) Unwrap() error { return r.error }

func readError(err error) error {
	// gomutants:disable-next-line BRANCH_IF reason="readError of a nil error matches no case below and returns nil"
	if err == nil {
		return nil
	}
	if revoked, ok := errors.AsType[accountprotocol.DeviceRevokedError](err); ok {
		return session.DeviceRevokedError{Chain: revoked.Chain, Cause: err}
	}
	if stale, ok := errors.AsType[accountprotocol.ChainStaleError](err); ok {
		return session.ChainStaleError{Head: stale.Head, Cause: err}
	}
	if limited, ok := errors.AsType[accountprotocol.RateLimitedError](err); ok {
		return session.RateLimitedError{RetryAfter: limited.RetryAfter, Cause: err}
	}
	for _, item := range []struct{ wire, domain error }{
		{accountprotocol.ErrAccountDeleted, session.ErrAccountDeleted},
		{accountprotocol.ErrUpdateRequired, session.ErrUpdateRequired},
		{accountprotocol.ErrUnauthenticated, session.ErrUnauthenticated},
		{accountprotocol.ErrUnreachable, session.ErrUnreachable},
		{accountprotocol.ErrRateLimited, session.ErrRateLimited},
		{accountprotocol.ErrRevokeBoundaryStale, session.ErrRevokeBoundaryStale},
		{accountprotocol.ErrNoDevice, session.ErrNoDevice},
		{accountprotocol.ErrChannelGone, relay.ErrChannelGone},
		{accountprotocol.ErrLinkBusy, relay.ErrLinkBusy},
		{accountprotocol.ErrAlreadySubscribed, subscription.ErrAlreadySubscribed},
		{accountprotocol.ErrBillingUnavailable, subscription.ErrBillingUnavailable},
		{accountprotocol.ErrNoActiveSubscription, subscription.ErrNoActiveSubscription},
		{accountprotocol.ErrSamePlan, subscription.ErrSamePlan},
		{accountprotocol.ErrUnknownPlan, subscription.ErrUnknownPlan},
		{accountprotocol.ErrKeyNotFound, subscription.ErrNoSuchKey},
		{accountprotocol.ErrKeyUsed, subscription.ErrKeyUsed},
		{accountprotocol.ErrPaymentReversed, subscription.ErrPaymentReversed},
		{accountprotocol.ErrPurchaseOfOtherAccount, subscription.ErrPurchaseOfOtherAccount},
		{accountprotocol.ErrPurchaseEnded, subscription.ErrPurchaseEnded},
		{accountprotocol.ErrUnknownPurchase, subscription.ErrUnknownPurchase},
	} {
		if errors.Is(err, item.wire) {
			return refusal{error: err, kind: item.domain}
		}
	}
	return err
}
