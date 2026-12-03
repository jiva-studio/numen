package syncprotocol

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/connect"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

var (
	// ErrUnauthenticated means the server refused the sign-in.
	ErrUnauthenticated = errors.New("the sync server refused the sign-in")
	// ErrUnreachable means the server did not answer in time or was not there.
	ErrUnreachable = errors.New("the sync server is unreachable")
)

// ReadError maps the failure of a call to the server to the errors of the protocol: a server of another version,
// a sign-in or a chain refused with the chain of the server (ChainStaleError), a revoke whose log heads moved
// (ErrRevokeBoundaryStale), a limit of the server that names a wait (RateLimitedError), a refused sign-in, a server that
// is not there. Each keeps the Connect error, so GetRequestID and the Retry-After of the server still answer. Any other
// failure is returned as it came.
func ReadError(err error) error {
	if revoked, ok := readDeviceRevoked(err); ok {
		return revoked
	}
	if stale, ok := readStaleRefusal(err); ok {
		return stale
	}
	if limited, ok := readRateLimited(err); ok {
		return limited
	}
	switch {
	case errors.Is(err, ErrUpdateRequired):
		return refusalError{sentinel: ErrUpdateRequired, cause: err}
	case connect.CodeOf(err) == connect.CodeUnauthenticated:
		return refusalError{sentinel: ErrUnauthenticated, cause: err}
	case connect.CodeOf(err) == connect.CodeUnavailable, connect.CodeOf(err) == connect.CodeDeadlineExceeded:
		return refusalError{sentinel: ErrUnreachable, cause: err}
	case isCanceledSocketError(err):
		return refusalError{sentinel: ErrUnreachable, cause: err}
	}
	return err
}

// GetRequestID returns the id the sync server gave to the call that failed with err, from its X-Request-Id header, or an
// empty string.
func GetRequestID(err error) string {
	if failure, ok := errors.AsType[*connect.Error](err); ok {
		return failure.Meta().Get(HeaderRequestID)
	}
	return ""
}

// isGeneralRefusal reports whether ReadError read err as a refusal that any call can get: a rate limit, a server of another
// version, a refused session or a server that is away.
func isGeneralRefusal(err error) bool {
	return errors.As(err, new(RateLimitedError)) || errors.Is(err, ErrUpdateRequired) || errors.Is(err, ErrUnauthenticated) || errors.Is(err, ErrUnreachable)
}

// readRateLimited reads a RESOURCE_EXHAUSTED that names a wait, in the detail RateLimited or in the header Retry-After, as
// RateLimitedError. One that names none, such as a lack of quota, is not a rate limit.
func readRateLimited(err error) (error, bool) {
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok || failure.Code() != connect.CodeResourceExhausted {
		return nil, false
	}
	for _, detail := range failure.Details() {
		if value, valueErr := detail.Value(); valueErr == nil {
			if limited, isLimited := value.(*syncv1.RateLimited); isLimited {
				return RateLimitedError{RetryAfter: time.Duration(limited.GetRetryAfterSeconds()) * time.Second, cause: failure}, true
			}
		}
	}
	wait, isNamed := readRetryAfter(failure.Meta().Get(HeaderRetryAfter))
	if !isNamed {
		return nil, false
	}
	return RateLimitedError{RetryAfter: wait, cause: failure}, true
}

// readRetryAfter reads a Retry-After in seconds. The sync server never sends an HTTP date.
func readRetryAfter(value string) (time.Duration, bool) {
	seconds, err := strconv.ParseUint(strings.TrimSpace(value), 10, 32)
	return time.Duration(seconds) * time.Second, err == nil
}

func isCanceledSocketError(err error) bool {
	return connect.CodeOf(err) == connect.CodeCanceled && !errors.Is(err, context.Canceled) &&
		(errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE))
}

// ReadCallError is ReadError for the calls of a session: it also maps the refusals of the server to ErrWriteNotAllowed,
// AccountRestrictedError (PERMISSION_DENIED with the detail AccountRestricted), ErrNoVault, ErrVaultExists, QuotaExceededError, BlobNotReadyError, BlobMissingError and MultipartIncompleteError, keeping the Connect error where there is one.
func ReadCallError(err error) error {
	err = ReadError(err)
	if isGeneralRefusal(err) {
		return err
	}
	var failure *connect.Error
	if !errors.As(err, &failure) {
		return err
	}
	if detailed := readDetail(failure); detailed != nil {
		return detailed
	}
	switch failure.Code() {
	case connect.CodePermissionDenied:
		return refusalError{sentinel: ErrWriteNotAllowed, cause: failure}
	case connect.CodeNotFound:
		return refusalError{sentinel: ErrNoVault, cause: failure}
	case connect.CodeAlreadyExists:
		return refusalError{sentinel: ErrVaultExists, cause: failure}
	}
	return err
}

func readDetail(failure *connect.Error) error {
	for _, detail := range failure.Details() {
		value, valueErr := detail.Value()
		if valueErr != nil {
			continue
		}
		switch refusal := value.(type) {
		case *syncv1.ChainStale:
			return refusalError{sentinel: ChainStaleError{Head: refusal.GetChain()}, cause: failure}
		case *syncv1.UploadReservationsFull:
			return refusalError{sentinel: ErrUploadReservationsFull, cause: failure}
		case *syncv1.QuotaExceeded:
			return QuotaExceededError{Used: refusal.GetUsedBytes(), Limit: refusal.GetLimitBytes(), cause: failure}
		case *syncv1.AccountRestricted:
			return AccountRestrictedError{Kind: refusal.GetKind(), ReasonCode: refusal.GetReasonCode(), cause: failure}
		case *syncv1.BlobNotReady:
			return BlobNotReadyError{Index: refusal.GetRevisionIndex(), cause: failure}
		case *syncv1.BlobMissing:
			return BlobMissingError{IDs: refusal.GetBlobIds(), cause: failure}
		case *syncv1.MultipartIncomplete:
			return MultipartIncompleteError{Missing: refusal.GetMissing(), WrongSize: refusal.GetWrongSize(), cause: failure}
		}
	}
	return nil
}

// ReadSubscriptionError is ReadError for the calls of the subscription service: it also maps an account that has a
// subscription to ErrAlreadySubscribed and a server that sells none to ErrBillingUnavailable.
func ReadSubscriptionError(err error) error {
	if failure, ok := errors.AsType[*connect.Error](err); ok {
		switch failure.Code() {
		case connect.CodeAlreadyExists:
			return refusalError{sentinel: ErrAlreadySubscribed, cause: failure}
		case connect.CodeUnimplemented:
			return refusalError{sentinel: ErrBillingUnavailable, cause: failure}
		case connect.CodeInvalidArgument:
			return refusalError{sentinel: ErrUnknownPlan, cause: failure}
		}
	}
	return ReadError(err)
}

// ReadChangePlanError is ReadError for the call of ChangePlan: a server of another version stays ErrUpdateRequired, and it maps FAILED_PRECONDITION to ErrNoActiveSubscription,
// ALREADY_EXISTS to ErrSamePlan, INVALID_ARGUMENT to ErrUnknownPlan and a server that sells none to ErrBillingUnavailable.
func ReadChangePlanError(err error) error {
	if errors.Is(err, ErrUpdateRequired) {
		return ErrUpdateRequired
	}
	if failure, ok := errors.AsType[*connect.Error](err); ok {
		switch failure.Code() {
		case connect.CodeFailedPrecondition:
			return refusalError{sentinel: ErrNoActiveSubscription, cause: failure}
		case connect.CodeAlreadyExists:
			return refusalError{sentinel: ErrSamePlan, cause: failure}
		case connect.CodeInvalidArgument:
			return refusalError{sentinel: ErrUnknownPlan, cause: failure}
		case connect.CodeUnimplemented:
			return refusalError{sentinel: ErrBillingUnavailable, cause: failure}
		}
	}
	return ReadError(err)
}

func readStaleRefusal(err error) (error, bool) {
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return nil, false
	}
	for _, detail := range failure.Details() {
		value, valueErr := detail.Value()
		if valueErr != nil {
			continue
		}
		switch stale := value.(type) {
		case *syncv1.ChainStale:
			return refusalError{sentinel: ChainStaleError{Head: stale.GetChain()}, cause: failure}, true
		case *syncv1.RevokeBoundaryStale:
			return refusalError{sentinel: ErrRevokeBoundaryStale, cause: failure}, true
		}
	}
	return nil, false
}

func readDeviceRevoked(err error) (error, bool) {
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return nil, false
	}
	for _, detail := range failure.Details() {
		if value, valueErr := detail.Value(); valueErr == nil {
			if revoked, isRevoked := value.(*syncv1.DeviceRevoked); isRevoked {
				return refusalError{sentinel: DeviceRevokedError{Chain: revoked.GetChain()}, cause: failure}, true
			}
		}
	}
	return nil, false
}

// ReadShareError is ReadCallError for the calls of the share service: it maps NOT_FOUND to ErrNoShare, ALREADY_EXISTS
// to ErrShareExists, and the detail ShareEnded to ShareEndedError.
func ReadShareError(err error) error {
	err = ReadError(err)
	if isGeneralRefusal(err) {
		return err
	}
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return err
	}
	for _, detail := range failure.Details() {
		if value, valueErr := detail.Value(); valueErr == nil {
			if ended, isEnded := value.(*syncv1.ShareEnded); isEnded {
				return ShareEndedError{Version: ended.GetVersion(), cause: failure}
			}
		}
	}
	switch failure.Code() {
	case connect.CodeNotFound:
		return refusalError{sentinel: ErrNoShare, cause: failure}
	case connect.CodeAlreadyExists:
		return refusalError{sentinel: ErrShareExists, cause: failure}
	}
	return ReadCallError(err)
}

// ReadLinkError is ReadError for the call of LinkSubscription: a server of another version stays ErrUpdateRequired, and it
// maps NOT_FOUND to ErrKeyNotFound, ALREADY_EXISTS to ErrKeyUsed, FAILED_PRECONDITION with the detail LinkRefused to
// ErrAlreadySubscribed or ErrPaymentReversed and a server that sells none to
// ErrBillingUnavailable.
func ReadLinkError(err error) error {
	err = ReadError(err)
	if isGeneralRefusal(err) {
		return err
	}
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return err
	}
	switch failure.Code() {
	case connect.CodeNotFound:
		return refusalError{sentinel: ErrKeyNotFound, cause: failure}
	case connect.CodeAlreadyExists:
		return refusalError{sentinel: ErrKeyUsed, cause: failure}
	case connect.CodeFailedPrecondition:
		if sentinel := readLinkRefusal(failure); sentinel != nil {
			return refusalError{sentinel: sentinel, cause: failure}
		}
	case connect.CodeUnimplemented:
		return refusalError{sentinel: ErrBillingUnavailable, cause: failure}
	}
	return err
}

func readLinkRefusal(failure *connect.Error) error {
	for _, detail := range failure.Details() {
		value, valueErr := detail.Value()
		if valueErr != nil {
			continue
		}
		if refused, isRefused := value.(*syncv1.LinkRefused); isRefused {
			switch refused.GetReason() {
			case syncv1.LinkRefusal_LINK_REFUSAL_ALREADY_SUBSCRIBED:
				return ErrAlreadySubscribed
			case syncv1.LinkRefusal_LINK_REFUSAL_PAYMENT_REVERSED:
				return ErrPaymentReversed
			case syncv1.LinkRefusal_LINK_REFUSAL_UNSPECIFIED:
			}
		}
	}
	return nil
}
