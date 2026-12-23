package accountprotocol

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

func newChainStaleFailure(t *testing.T, chain []byte) *connect.Error {
	t.Helper()
	failure := connect.NewError(connect.CodeFailedPrecondition, errors.New("the chain is stale"))
	detail, err := connect.NewErrorDetail(&accountv1.ChainStale{Chain: chain})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)
	return failure
}

func TestReadErrorMapsAChainStaleDetailToTheChainOfTheServer(t *testing.T) {
	err := ReadError(newChainStaleFailure(t, []byte("winner-chain")))

	stale, isStale := errors.AsType[ChainStaleError](err)
	if !isStale || string(stale.Head) != "winner-chain" {
		t.Errorf("ReadError = %v, want ChainStaleError with the chain of the server", err)
	}
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("code = %v, want FailedPrecondition", connect.CodeOf(err))
	}
}

func TestReadErrorReturnsAFailedPreconditionWithoutADetailUnchanged(t *testing.T) {
	failure := connect.NewError(connect.CodeFailedPrecondition, errors.New("not ready"))

	if err := ReadError(failure); !errors.Is(err, failure) {
		t.Errorf("ReadError = %v, want the failure unchanged", err)
	}
}

func TestReadAccountErrorKeepsTheChainOfTheServerOfAChainStaleDetail(t *testing.T) {
	err := ReadAccountError(newChainStaleFailure(t, []byte("winner-chain")))

	if stale, isStale := errors.AsType[ChainStaleError](err); !isStale || string(stale.Head) != "winner-chain" {
		t.Errorf("ReadAccountError = %v, want ChainStaleError with the chain of the server", err)
	}
}

func newRevokeBoundaryStaleFailure(t *testing.T) *connect.Error {
	t.Helper()
	failure := connect.NewError(connect.CodeFailedPrecondition, errors.New("a log moved past the boundary"))
	detail, err := connect.NewErrorDetail(&accountv1.RevokeBoundaryStale{})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)
	return failure
}

func TestReadErrorMapsARevokeBoundaryStaleDetail(t *testing.T) {
	err := ReadError(newRevokeBoundaryStaleFailure(t))

	if !errors.Is(err, ErrRevokeBoundaryStale) {
		t.Errorf("ReadError = %v, want ErrRevokeBoundaryStale", err)
	}
	if stale, isStale := errors.AsType[ChainStaleError](err); isStale {
		t.Errorf("ReadError = %v, want no ChainStaleError", stale)
	}
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("code = %v, want FailedPrecondition", connect.CodeOf(err))
	}
}

func TestReadAccountErrorMapsARevokeBoundaryStaleDetail(t *testing.T) {
	if err := ReadAccountError(newRevokeBoundaryStaleFailure(t)); !errors.Is(err, ErrRevokeBoundaryStale) {
		t.Errorf("ReadAccountError = %v, want ErrRevokeBoundaryStale", err)
	}
}

func newUpdateRequiredFailure(t *testing.T) *connect.Error {
	t.Helper()
	failure := connect.NewError(connect.CodeFailedPrecondition, ErrUpdateRequired)
	detail, err := connect.NewErrorDetail(&accountv1.UpdateRequired{ServerVersion: Version + 1})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)
	failure.Meta().Set(HeaderRequestID, "request-7")
	return failure
}

func TestReadChangePlanErrorKeepsTheConnectErrorOfAnUpdateRequired(t *testing.T) {
	err := ReadChangePlanError(newUpdateRequiredFailure(t))

	if !errors.Is(err, ErrUpdateRequired) || connect.CodeOf(err) != connect.CodeFailedPrecondition || getRequestID(err) != "request-7" {
		t.Errorf("ReadChangePlanError = %v (code %v, request id %q), want ErrUpdateRequired with the Connect error kept", err, connect.CodeOf(err), getRequestID(err))
	}
	if errors.Is(err, ErrNoActiveSubscription) {
		t.Errorf("ReadChangePlanError = %v, want no ErrNoActiveSubscription", err)
	}
}

func TestReadResumeErrorKeepsAnUpdateRequiredApartFromNoActiveSubscription(t *testing.T) {
	err := ReadResumeError(newUpdateRequiredFailure(t))

	if !errors.Is(err, ErrUpdateRequired) || getRequestID(err) != "request-7" {
		t.Errorf("ReadResumeError = %v, want ErrUpdateRequired with the Connect error kept", err)
	}
	if errors.Is(err, ErrNoActiveSubscription) {
		t.Errorf("ReadResumeError = %v, want no ErrNoActiveSubscription", err)
	}
}

func getRequestID(err error) string {
	if failure, ok := errors.AsType[*connect.Error](err); ok {
		return failure.Meta().Get(HeaderRequestID)
	}
	return ""
}

func newAccountDeletedFailure(t *testing.T) *connect.Error {
	t.Helper()
	failure := connect.NewError(connect.CodeUnauthenticated, errors.New("the account is being deleted"))
	detail, err := connect.NewErrorDetail(&accountv1.AccountDeleted{})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)
	return failure
}

func TestReadErrorMapsAnAccountDeletedDetailToErrAccountDeleted(t *testing.T) {
	err := ReadError(newAccountDeletedFailure(t))

	if !errors.Is(err, ErrAccountDeleted) {
		t.Errorf("ReadError = %v, want ErrAccountDeleted", err)
	}
	if errors.Is(err, ErrUnauthenticated) {
		t.Errorf("ReadError = %v, want no ErrUnauthenticated: the error detail says why", err)
	}
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("code = %v, want Unauthenticated", connect.CodeOf(err))
	}
}

func TestReadErrorMapsAnUnauthenticatedWithoutADetailToErrUnauthenticated(t *testing.T) {
	err := ReadError(connect.NewError(connect.CodeUnauthenticated, errors.New("bad signature")))

	if !errors.Is(err, ErrUnauthenticated) || errors.Is(err, ErrAccountDeleted) {
		t.Errorf("ReadError = %v, want ErrUnauthenticated only", err)
	}
}

func newDeviceRevokedFailure(t *testing.T, chain []byte) *connect.Error {
	t.Helper()
	failure := connect.NewError(connect.CodeUnauthenticated, errors.New("the device is revoked"))
	detail, err := connect.NewErrorDetail(&accountv1.DeviceRevoked{Chain: chain})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)
	return failure
}

func TestReadErrorMapsADeviceRevokedDetailToTheChainOfTheServer(t *testing.T) {
	err := ReadError(newDeviceRevokedFailure(t, []byte("chain-without-this-device")))

	revoked, isRevoked := errors.AsType[DeviceRevokedError](err)
	if !isRevoked || string(revoked.Chain) != "chain-without-this-device" {
		t.Errorf("ReadError = %v, want DeviceRevokedError with the chain of the server", err)
	}
	if errors.Is(err, ErrUnauthenticated) {
		t.Errorf("ReadError = %v, want no ErrUnauthenticated: the error detail says why", err)
	}
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("code = %v, want Unauthenticated", connect.CodeOf(err))
	}
}

func TestEveryReaderReturnsAFailureThatDidNotComeFromTheServerUnchanged(t *testing.T) {
	failure := errors.New("the disk of this device is full")
	for name, read := range map[string]func(error) error{
		"ReadError":                  ReadError,
		"ReadAccountError":           ReadAccountError,
		"ReadEndDeviceSessionsError": ReadEndDeviceSessionsError,
		"ReadSubscriptionError":      ReadSubscriptionError,
		"ReadChangePlanError":        ReadChangePlanError,
		"ReadResumeError":            ReadResumeError,
		"ReadLinkError":              ReadLinkError,
		"ReadStorePurchaseError":     ReadStorePurchaseError,
	} {
		if err := read(failure); !errors.Is(err, failure) {
			t.Errorf("%s = %v, want the failure unchanged", name, err)
		}
	}
}

func TestServiceReaders_ReturnAGeneralErrorForAnyCode(t *testing.T) {
	for name, cause := range map[string]error{
		"a limit of the server": RateLimitedError{RetryAfter: 5 * time.Second},
		"another version":       ErrUpdateRequired,
		"a failed sign-in":      ErrUnauthenticated,
		"no server":             ErrUnreachable,
	} {
		for reader, call := range map[string]struct {
			read  func(error) error
			code  connect.Code
			wrong error
		}{
			"ReadAccountError":           {read: ReadAccountError, code: connect.CodePermissionDenied, wrong: ErrWriteNotAllowed},
			"ReadEndDeviceSessionsError": {read: ReadEndDeviceSessionsError, code: connect.CodeNotFound, wrong: ErrNoDevice},
			"ReadLinkError":              {read: ReadLinkError, code: connect.CodeNotFound, wrong: ErrKeyNotFound},
			"ReadStorePurchaseError":     {read: ReadStorePurchaseError, code: connect.CodeNotFound, wrong: ErrUnknownPurchase},
		} {
			err := call.read(connect.NewError(call.code, cause))

			if errors.Is(err, call.wrong) {
				t.Errorf("%s of %s = %v, want no %v", reader, name, err, call.wrong)
			}
			if _, isLimited := errors.AsType[RateLimitedError](cause); isLimited {
				if _, keeps := errors.AsType[RateLimitedError](err); !keeps {
					t.Errorf("%s of %s = %v, want the RateLimitedError kept", reader, name, err)
				}
			} else if !errors.Is(err, cause) {
				t.Errorf("%s of %s = %v, want %v kept", reader, name, err, cause)
			}
		}
	}
}

func TestReadError_AsksToUpdateForAServerOfAnotherVersion(t *testing.T) {
	if err := ReadError(newUpdateRequiredFailure(t)); err.Error() != ErrUpdateRequired.Error() {
		t.Errorf("ReadError = %q, want %q", err, ErrUpdateRequired)
	}
}

func TestReadErrorReadsACanceledCallOnABrokenSocketAsUnreachable(t *testing.T) {
	for name, one := range map[string]struct {
		failure       error
		isUnreachable bool
	}{
		"a reset connection":            {failure: connect.NewError(connect.CodeCanceled, fmt.Errorf("read tcp: %w", syscall.ECONNRESET)), isUnreachable: true},
		"a broken pipe":                 {failure: connect.NewError(connect.CodeCanceled, fmt.Errorf("write tcp: %w", syscall.EPIPE)), isUnreachable: true},
		"a call the caller canceled":    {failure: connect.NewError(connect.CodeCanceled, errors.Join(context.Canceled, syscall.ECONNRESET))},
		"a cancellation with no socket": {failure: connect.NewError(connect.CodeCanceled, errors.New("the stream ended"))},
		"a reset that is not canceled":  {failure: connect.NewError(connect.CodeUnknown, fmt.Errorf("read tcp: %w", syscall.ECONNRESET))},
	} {
		if err := ReadError(one.failure); errors.Is(err, ErrUnreachable) != one.isUnreachable {
			t.Errorf("ReadError of %s = %v, unreachable should be %v", name, err, one.isUnreachable)
		}
	}
}

func TestReadBusyAnswerReadsTheWaitOfA429OrA503Only(t *testing.T) {
	header := http.Header{HeaderRetryAfter: {"7"}}
	for status, isBusy := range map[int]bool{
		http.StatusTooManyRequests:     true,
		http.StatusServiceUnavailable:  true,
		http.StatusInternalServerError: false,
		http.StatusOK:                  false,
	} {
		limited, ok := ReadBusyAnswer(status, header)
		if ok != isBusy {
			t.Errorf("ReadBusyAnswer(%d) = %v, busy should be %v", status, ok, isBusy)
		}
		if isBusy && limited.RetryAfter != 7*time.Second {
			t.Errorf("ReadBusyAnswer(%d) waits %s, want 7s", status, limited.RetryAfter)
		}
	}
}

func TestReadBusyAnswer_ReadsAWaitOf32BitsOfSeconds(t *testing.T) {
	if limited, ok := ReadBusyAnswer(http.StatusTooManyRequests, http.Header{HeaderRetryAfter: {"4294967295"}}); !ok || limited.RetryAfter != 4294967295*time.Second {
		t.Errorf("ReadBusyAnswer of the longest wait = %v, %v, want a wait of 4294967295s", limited, ok)
	}
	if past, ok := ReadBusyAnswer(http.StatusTooManyRequests, http.Header{HeaderRetryAfter: {"4294967296"}}); ok {
		t.Errorf("ReadBusyAnswer of a wait past 32 bits = %v, want no named wait", past)
	}
}

func TestReadErrorMapsAnAccountDeletedDetailOnlyOnAFailedSignIn(t *testing.T) {
	failure := connect.NewError(connect.CodePermissionDenied, errors.New("permission denied"))
	detail, err := connect.NewErrorDetail(&accountv1.AccountDeleted{})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)

	if err := ReadError(failure); errors.Is(err, ErrAccountDeleted) {
		t.Errorf("ReadError of PermissionDenied = %v, want no ErrAccountDeleted", err)
	}
}

func TestReadResumeErrorMapsAnAccountThatHasASubscription(t *testing.T) {
	err := ReadResumeError(connect.NewError(connect.CodeAlreadyExists, errors.New("subscribed")))

	if !errors.Is(err, ErrAlreadySubscribed) || errors.Is(err, ErrNoActiveSubscription) {
		t.Errorf("ReadResumeError of AlreadyExists = %v, want ErrAlreadySubscribed only", err)
	}
}

func TestReadAccountErrorKeepsTheCodeOfARestrictedAccount(t *testing.T) {
	failure := connect.NewError(connect.CodePermissionDenied, errors.New("restricted"))
	detail, err := connect.NewErrorDetail(&accountv1.AccountRestricted{ReasonCode: "chargeback"})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)

	err = ReadAccountError(failure)

	if _, isRestricted := errors.AsType[AccountRestrictedError](err); !isRestricted || connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("ReadAccountError = %v (code %v), want AccountRestrictedError with PermissionDenied", err, connect.CodeOf(err))
	}
}

func TestARateLimitedErrorNamesTheWait(t *testing.T) {
	if err := (RateLimitedError{RetryAfter: 5 * time.Second}); !strings.Contains(err.Error(), "5s") {
		t.Errorf("RateLimitedError = %q, want it to name 5s", err)
	}
}

func TestReadLinkError_ReturnsAnUnknownErrorUnchanged(t *testing.T) {
	for name, failure := range map[string]*connect.Error{
		"a precondition without a reason": connect.NewError(connect.CodeFailedPrecondition, errors.New("not linkable")),
		"a failure of the server":         connect.NewError(connect.CodeInternal, errors.New("the database is down")),
	} {
		if err := ReadLinkError(failure); !errors.Is(err, failure) || errors.Is(err, ErrAlreadySubscribed) || errors.Is(err, ErrPaymentReversed) {
			t.Errorf("ReadLinkError of %s = %v, want the failure unchanged", name, err)
		}
	}
}

func TestAnAccountRestrictedErrorNamesTheReasonOfTheOperator(t *testing.T) {
	if err := (AccountRestrictedError{ReasonCode: "chargeback"}); !strings.Contains(err.Error(), "chargeback") {
		t.Errorf("AccountRestrictedError = %q, want it to name the reason chargeback", err)
	}
}

func newFailedPrecondition(t *testing.T, messages ...proto.Message) *connect.Error {
	t.Helper()
	failure := connect.NewError(connect.CodeFailedPrecondition, errors.New("the server refuses the call"))
	for _, message := range messages {
		detail, err := connect.NewErrorDetail(message)
		if err != nil {
			t.Fatal(err)
		}
		failure.AddDetail(detail)
	}
	return failure
}

func newUnknownDetail() *anypb.Any {
	return &anypb.Any{TypeUrl: "type.googleapis.com/numen.account.v9.NoSuchDetail", Value: []byte{0x08, 0x01}}
}

func TestEveryReaderReadsTheDetailThatFollowsADetailOfANewerServer(t *testing.T) {
	for name, one := range map[string]struct {
		read    func(error) error
		failure *connect.Error
		want    error
	}{
		"a stale chain": {
			read:    ReadError,
			failure: newFailedPrecondition(t, newUnknownDetail(), &accountv1.RevokeBoundaryStale{}),
			want:    ErrRevokeBoundaryStale,
		},
		"a refused link": {
			read:    ReadLinkError,
			failure: newFailedPrecondition(t, newUnknownDetail(), &accountv1.LinkRefused{Reason: accountv1.LinkRefusal_LINK_REFUSAL_PAYMENT_REVERSED}),
			want:    ErrPaymentReversed,
		},
		"a refused purchase": {
			read:    ReadStorePurchaseError,
			failure: newFailedPrecondition(t, newUnknownDetail(), &accountv1.StorePurchaseFailed{Error: accountv1.StorePurchaseError_STORE_PURCHASE_ERROR_ENDED}),
			want:    ErrPurchaseEnded,
		},
		"a server of another version": {
			read:    readUpdateRequired,
			failure: newFailedPrecondition(t, newUnknownDetail(), &accountv1.UpdateRequired{ServerVersion: Version + 1}),
			want:    ErrUpdateRequired,
		},
	} {
		if err := one.read(one.failure); !errors.Is(err, one.want) {
			t.Errorf("%s: read = %v, want %v", name, err, one.want)
		}
	}
}
