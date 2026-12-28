package cloud

import (
	"errors"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

type classifiedError struct {
	error
	kind error
}

func (e classifiedError) Is(target error) bool { return target == e.kind }
func (e classifiedError) Unwrap() error        { return e.error }

func classifyError(err error) error {
	if err == nil {
		return nil
	}
	if kind, ok := findErrorKind(err); ok {
		return classifiedError{error: err, kind: kind}
	}
	return classifyDetail(err)
}

func findErrorKind(err error) (error, bool) {
	for _, item := range []struct{ wire, domain error }{
		{accountprotocol.ErrUnreachable, session.ErrUnreachable},
		{accountprotocol.ErrUnauthenticated, session.ErrUnauthenticated},
		{accountprotocol.ErrUpdateRequired, session.ErrUpdateRequired},
		{accountprotocol.ErrInsecureAddress, session.ErrInsecureAddress},
		{accountprotocol.ErrRateLimited, session.ErrRateLimited},
		{accountprotocol.ErrRevokeBoundaryStale, session.ErrRevokeBoundaryStale},
		{syncprotocol.ErrNoVault, vaultlink.ErrNoVault},
		{syncprotocol.ErrUploadReservationsFull, transfer.ErrUploadReservationsFull},
		{accountprotocol.ErrWriteNotAllowed, transfer.ErrWriteNotAllowed},
		{syncprotocol.ErrInvalidRevision, transfer.ErrInvalidRevision},
		{syncclient.ErrTransferStalled, transfer.ErrTransferStalled},
		{accountprotocol.ErrAlreadySubscribed, subscription.ErrAlreadySubscribed},
		{accountprotocol.ErrBillingUnavailable, subscription.ErrBillingUnavailable},
		{accountprotocol.ErrNoActiveSubscription, subscription.ErrNoActiveSubscription},
		{accountprotocol.ErrSamePlan, subscription.ErrSamePlan},
		{accountprotocol.ErrUnknownPlan, subscription.ErrUnknownPlan},
		{accountprotocol.ErrKeyNotFound, subscription.ErrNoSuchKey},
		{accountprotocol.ErrKeyUsed, subscription.ErrKeyUsed},
		{accountprotocol.ErrPaymentReversed, subscription.ErrPaymentReversed},
	} {
		if errors.Is(err, item.wire) {
			return item.domain, true
		}
	}
	return nil, false
}

func classifyDetail(err error) error {
	if storage, ok := errors.AsType[syncclient.StorageError](err); ok {
		return transfer.StorageError{Status: storage.Status, Code: storage.Code, RetryAfter: storage.RetryAfter, Cause: err}
	}
	if quota, ok := errors.AsType[syncprotocol.QuotaExceededError](err); ok {
		return transfer.QuotaExceededError{Used: quota.Used, Limit: quota.Limit, Cause: err}
	}
	if restricted, ok := errors.AsType[accountprotocol.AccountRestrictedError](err); ok {
		return transfer.AccountRestrictedError{ReasonCode: restricted.ReasonCode, Cause: err}
	}
	if blob, ok := errors.AsType[syncprotocol.BlobNotReadyError](err); ok {
		return transfer.BlobNotReadyError{Index: blob.Index, Cause: err}
	}
	if stale, ok := errors.AsType[accountprotocol.ChainStaleError](err); ok {
		return session.ChainStaleError{Head: stale.Head, Cause: err}
	}
	if limited, ok := errors.AsType[accountprotocol.RateLimitedError](err); ok {
		return session.RateLimitedError{RetryAfter: limited.RetryAfter, Cause: err}
	}
	return err
}

// CheckAddress validates the address used to send an authenticated request.
func CheckAddress(address string) error {
	return classifyError(accountprotocol.CheckServerAddress(address))
}
