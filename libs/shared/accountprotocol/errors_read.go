package accountprotocol

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/connect"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

var (
	// ErrUnauthenticated means the server refused the sign-in.
	ErrUnauthenticated = errors.New("the server refused the sign-in")
	// ErrUnreachable means the server did not answer in time or was not there.
	ErrUnreachable = errors.New("the server is unreachable")
)

// ReadError maps the failure of a call to the server to the errors of the protocol: a server of another version,
// a sign-in refused for an account the person deleted (ErrAccountDeleted), a sign-in or a chain refused with the chain
// of the server (ChainStaleError), a revoke whose log heads moved (ErrRevokeBoundaryStale), a limit of the server that
// names a wait (RateLimitedError), a refused sign-in, a server that is not there. Each keeps the Connect error, so the
// Retry-After of the server still answers. Any other failure is returned as it came.
func ReadError(err error) error {
	if revoked, ok := readDeviceRevoked(err); ok {
		return revoked
	}
	if deleted, ok := readAccountDeleted(err); ok {
		return deleted
	}
	if stale, ok := readStaleRefusal(err); ok {
		return stale
	}
	if limited, ok := readRateLimited(err); ok {
		return limited
	}
	if limited, ok := errors.AsType[RateLimitedError](err); ok {
		return RateLimitedError{RetryAfter: limited.RetryAfter, cause: err}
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

func isGeneralRefusal(err error) bool {
	return errors.As(err, new(RateLimitedError)) || errors.Is(err, ErrUpdateRequired) || errors.Is(err, ErrUnauthenticated) || errors.Is(err, ErrUnreachable)
}

func readRateLimited(err error) (error, bool) {
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok || failure.Code() != connect.CodeResourceExhausted {
		return nil, false
	}
	for _, detail := range failure.Details() {
		if value, valueErr := detail.Value(); valueErr == nil {
			if limited, isLimited := value.(*accountv1.RateLimited); isLimited {
				return RateLimitedError{RetryAfter: time.Duration(limited.GetRetryAfterSeconds()) * time.Second, cause: failure}, true
			}
		}
	}
	wait, isNamed := ReadRetryAfter(failure.Meta())
	if !isNamed {
		return nil, false
	}
	return RateLimitedError{RetryAfter: wait, cause: failure}, true
}

// ReadRetryAfter returns the wait a Retry-After header names in seconds, and false when it names none.
func ReadRetryAfter(header http.Header) (time.Duration, bool) {
	seconds, err := strconv.ParseUint(strings.TrimSpace(header.Get(HeaderRetryAfter)), 10, 32)
	return time.Duration(seconds) * time.Second, err == nil
}

func isCanceledSocketError(err error) bool {
	return connect.CodeOf(err) == connect.CodeCanceled && !errors.Is(err, context.Canceled) &&
		(errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE))
}

// ReadAccountError is ReadError for the calls of the account service: it also maps PERMISSION_DENIED to
// AccountRestrictedError when it carries the detail AccountRestricted, and to ErrWriteNotAllowed otherwise, such as for
// a session whose sign-in may not make the call.
func ReadAccountError(err error) error {
	err = ReadError(err)
	if isGeneralRefusal(err) {
		return err
	}
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok || failure.Code() != connect.CodePermissionDenied {
		return err
	}
	for _, detail := range failure.Details() {
		if value, valueErr := detail.Value(); valueErr == nil {
			if restricted, isRestricted := value.(*accountv1.AccountRestricted); isRestricted {
				return AccountRestrictedError{Kind: restricted.GetKind(), ReasonCode: restricted.GetReasonCode(), cause: failure}
			}
		}
	}
	return refusalError{sentinel: ErrWriteNotAllowed, cause: failure}
}

// ReadEndDeviceSessionsError is ReadAccountError for the call of EndDeviceSessions: it also maps NOT_FOUND to
// ErrNoDevice and INVALID_ARGUMENT to ErrOwnDevice.
func ReadEndDeviceSessionsError(err error) error {
	err = ReadAccountError(err)
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok || isGeneralRefusal(err) {
		return err
	}
	switch failure.Code() {
	case connect.CodeNotFound:
		return refusalError{sentinel: ErrNoDevice, cause: failure}
	case connect.CodeInvalidArgument:
		return refusalError{sentinel: ErrOwnDevice, cause: failure}
	default:
		return err
	}
}

// ReadSubscriptionError is ReadError for the calls of the subscription service: it also maps an account that has a
// subscription to ErrAlreadySubscribed and a server that sells none to ErrBillingUnavailable.
func ReadSubscriptionError(err error) error {
	failure, ok := errors.AsType[*connect.Error](err)
	// gomutants:disable-next-line BRANCH_IF reason="Code of a nil connect.Error is CodeUnknown, which the default case reads with ReadError"
	if !ok {
		return ReadError(err)
	}
	switch failure.Code() {
	case connect.CodeAlreadyExists:
		return refusalError{sentinel: ErrAlreadySubscribed, cause: failure}
	case connect.CodeUnimplemented:
		return refusalError{sentinel: ErrBillingUnavailable, cause: failure}
	case connect.CodeInvalidArgument:
		return refusalError{sentinel: ErrUnknownPlan, cause: failure}
	default:
		return ReadError(err)
	}
}

// ReadChangePlanError is ReadError for the call of ChangePlan: a server of another version stays ErrUpdateRequired, and it maps FAILED_PRECONDITION to ErrNoActiveSubscription,
// ALREADY_EXISTS to ErrSamePlan, INVALID_ARGUMENT to ErrUnknownPlan and a server that sells none to ErrBillingUnavailable.
func ReadChangePlanError(err error) error {
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok || errors.Is(err, ErrUpdateRequired) {
		return ReadError(err)
	}
	switch failure.Code() {
	case connect.CodeFailedPrecondition:
		return refusalError{sentinel: ErrNoActiveSubscription, cause: failure}
	case connect.CodeAlreadyExists:
		return refusalError{sentinel: ErrSamePlan, cause: failure}
	case connect.CodeInvalidArgument:
		return refusalError{sentinel: ErrUnknownPlan, cause: failure}
	case connect.CodeUnimplemented:
		return refusalError{sentinel: ErrBillingUnavailable, cause: failure}
	default:
		return ReadError(err)
	}
}

// ReadResumeError is ReadSubscriptionError for the call of ResumeSubscription: it also maps FAILED_PRECONDITION, a subscription
// that is not scheduled to cancel or an account that may not resume it, to ErrNoActiveSubscription.
func ReadResumeError(err error) error {
	if failure, ok := errors.AsType[*connect.Error](err); ok && failure.Code() == connect.CodeFailedPrecondition && !errors.Is(err, ErrUpdateRequired) {
		return refusalError{sentinel: ErrNoActiveSubscription, cause: failure}
	}
	return ReadSubscriptionError(err)
}

func readStaleRefusal(err error) (error, bool) {
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return nil, false
	}
	for _, detail := range failure.Details() {
		value, valueErr := detail.Value()
		// gomutants:disable-next-line BRANCH_IF reason="a detail that does not decode has a nil value, which no case of the switch matches"
		if valueErr != nil {
			continue
		}
		switch stale := value.(type) {
		case *accountv1.ChainStale:
			return refusalError{sentinel: ChainStaleError{Head: stale.GetChain()}, cause: failure}, true
		case *accountv1.RevokeBoundaryStale:
			return refusalError{sentinel: ErrRevokeBoundaryStale, cause: failure}, true
		}
	}
	return nil, false
}

func readAccountDeleted(err error) (error, bool) {
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok || failure.Code() != connect.CodeUnauthenticated {
		return nil, false
	}
	for _, detail := range failure.Details() {
		if value, valueErr := detail.Value(); valueErr == nil {
			if _, isDeleted := value.(*accountv1.AccountDeleted); isDeleted {
				return refusalError{sentinel: ErrAccountDeleted, cause: failure}, true
			}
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
			if revoked, isRevoked := value.(*accountv1.DeviceRevoked); isRevoked {
				return refusalError{sentinel: DeviceRevokedError{Chain: revoked.GetChain()}, cause: failure}, true
			}
		}
	}
	return nil, false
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
	// gomutants:disable-next-line BRANCH_IF reason="Code of a nil connect.Error is CodeUnknown, which the default case returns as it came"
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
		return err
	case connect.CodeUnimplemented:
		return refusalError{sentinel: ErrBillingUnavailable, cause: failure}
	default:
		return err
	}
}

func readLinkRefusal(failure *connect.Error) error {
	for _, detail := range failure.Details() {
		value, valueErr := detail.Value()
		// gomutants:disable-next-line BRANCH_IF reason="a detail that does not decode has a nil value, which matches no LinkRefused"
		if valueErr != nil {
			continue
		}
		if refused, isRefused := value.(*accountv1.LinkRefused); isRefused {
			switch refused.GetReason() {
			case accountv1.LinkRefusal_LINK_REFUSAL_ALREADY_SUBSCRIBED:
				return ErrAlreadySubscribed
			case accountv1.LinkRefusal_LINK_REFUSAL_PAYMENT_REVERSED:
				return ErrPaymentReversed
			case accountv1.LinkRefusal_LINK_REFUSAL_UNSPECIFIED:
			}
		}
	}
	return nil
}

// ReadBusyAnswer returns the RateLimitedError of an answer of the server that takes no call for now: 429 or 503 with a
// Retry-After in seconds, such as the answer of its limit of calls of one account at once. Such an answer has no
// Connect body, so the wait and the X-Request-ID would be lost on the way to the caller; the error keeps both. The answer
// of a deletion that is pending names a wait too, and is not busy.
func ReadBusyAnswer(status int, header http.Header) (RateLimitedError, bool) {
	if (status != http.StatusServiceUnavailable && status != http.StatusTooManyRequests) || header.Get(HeaderDeletionState) != "" {
		return RateLimitedError{}, false
	}
	wait, isNamed := ReadRetryAfter(header)
	if !isNamed {
		return RateLimitedError{}, false
	}
	answer := connect.NewError(connect.CodeUnavailable, fmt.Errorf("the server answered %d", status))
	answer.Meta().Set(HeaderRequestID, header.Get(HeaderRequestID))
	return RateLimitedError{RetryAfter: wait, cause: answer}, true
}
