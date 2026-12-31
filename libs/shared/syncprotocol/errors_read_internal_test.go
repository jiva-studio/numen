package syncprotocol

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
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

func TestReadCallErrorKeepsTheChainOfTheServerOfAChainStaleDetail(t *testing.T) {
	err := ReadCallError(newChainStaleFailure(t, []byte("winner-chain")))

	if stale, isStale := errors.AsType[accountprotocol.ChainStaleError](err); !isStale || string(stale.Head) != "winner-chain" {
		t.Errorf("ReadCallError = %v, want ChainStaleError with the chain of the server", err)
	}
}

func TestReadCallErrorMapsARevokeBoundaryStaleDetail(t *testing.T) {
	failure := connect.NewError(connect.CodeFailedPrecondition, errors.New("a log moved past the boundary"))
	detail, err := connect.NewErrorDetail(&accountv1.RevokeBoundaryStale{})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)

	if err := ReadCallError(failure); !errors.Is(err, accountprotocol.ErrRevokeBoundaryStale) {
		t.Errorf("ReadCallError = %v, want ErrRevokeBoundaryStale", err)
	}
}

func TestReadCallErrorMapsAPermissionDeniedWithoutADetailToWriteNotAllowed(t *testing.T) {
	err := ReadCallError(connect.NewError(connect.CodePermissionDenied, errors.New("no write")))

	if !errors.Is(err, accountprotocol.ErrWriteNotAllowed) {
		t.Errorf("ReadCallError = %v, want ErrWriteNotAllowed", err)
	}
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("code = %v, want PermissionDenied", connect.CodeOf(err))
	}
}

func TestReadErrorsPreservePlainErrorsAndRequestIDs(t *testing.T) {
	t.Parallel()
	plain := errors.New("local failure")
	for _, read := range []func(error) error{ReadCallError, ReadShareError} {
		if got := read(plain); !errors.Is(got, plain) || GetRequestID(got) != "" {
			t.Errorf("plain error = %v, want the original error and no request id", got)
		}
	}
	refusal := connect.NewError(connect.CodeNotFound, errors.New("missing"))
	refusal.Meta().Set(accountprotocol.HeaderRequestID, "request-1")
	got := ReadCallError(refusal)
	if got.Error() != ErrNoVault.Error() || GetRequestID(got) != "request-1" {
		t.Errorf("refusal = %v, id %q, want the no-vault message and request id", got, GetRequestID(got))
	}
}

func TestReadShareErrorReturnsTheWaitOfAWrappedRateLimit(t *testing.T) {
	t.Parallel()
	failure := fmt.Errorf("share log: %w", accountprotocol.RateLimitedError{RetryAfter: time.Minute})
	got := ReadShareError(failure)
	limit, ok := errors.AsType[accountprotocol.RateLimitedError](got)
	if !ok || limit.RetryAfter != time.Minute || got.Error() != limit.Error() || !errors.Is(got, failure) {
		t.Errorf("ReadShareError = %v, want the rate limit with its wait and cause", got)
	}
}

func TestReadErrorsPreserveAccountErrorsWithAQuotaDetail(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		code connect.Code
		want error
	}{
		{connect.CodeUnauthenticated, accountprotocol.ErrUnauthenticated},
		{connect.CodeUnavailable, accountprotocol.ErrUnreachable},
		{connect.CodeFailedPrecondition, accountprotocol.ErrUpdateRequired},
		{connect.CodeNotFound, accountprotocol.ErrUpdateRequired},
		{connect.CodeResourceExhausted, accountprotocol.RateLimitedError{RetryAfter: time.Second}},
	} {
		failure := connect.NewError(one.code, one.want)
		failure.Meta().Set("Retry-After", "1")
		detail, err := connect.NewErrorDetail(&syncv1.QuotaExceeded{UsedBytes: 2, LimitBytes: 1})
		if err != nil {
			t.Fatal(err)
		}
		failure.AddDetail(detail)
		for _, read := range []func(error) error{ReadCallError, ReadShareError} {
			got := read(failure)
			if !errors.Is(got, one.want) || errors.As(got, new(QuotaExceededError)) || errors.Is(got, ErrNoShare) || connect.CodeOf(got) != one.code {
				t.Errorf("%v = %v, want the general refusal with its code", one.code, got)
			}
		}
	}
}

func TestShareErrorsKeepTheirCauseAndMatchOnlyTheirSentinel(t *testing.T) {
	t.Parallel()
	cause := errors.New("server failure")
	for _, one := range []struct {
		err, sentinel error
	}{
		{ShareEndedError{Version: 4, cause: cause}, nil},
		{ShareFullError{MaxReaders: 20, cause: cause}, ErrShareFull},
		{LogFullError{Bound: "share_entries", cause: cause}, ErrLogFull},
	} {
		if !errors.Is(one.err, cause) || errors.Is(one.err, ErrNoShare) {
			t.Errorf("%v: want the cause and no unrelated refusal", one.err)
		}
		if one.sentinel != nil && !errors.Is(one.err, one.sentinel) {
			t.Errorf("%v: want %v", one.err, one.sentinel)
		}
	}
}

func TestReadCallErrorKeepsUnknownFailures(t *testing.T) {
	t.Parallel()
	failure := connect.NewError(connect.CodeInternal, errors.New("failure"))
	detail, err := connect.NewErrorDetail(&syncv1.ShareFull{MaxReaders: 10})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)
	wrapped := fmt.Errorf("catalog: %w", failure)
	if got := ReadCallError(wrapped); !errors.Is(got, wrapped) {
		t.Errorf("ReadCallError = %v, want the original wrapped failure", got)
	}
}

func TestReadCallErrorReportsBothListsOfAnIncompleteUpload(t *testing.T) {
	t.Parallel()
	failure := connect.NewError(connect.CodeFailedPrecondition, errors.New("incomplete"))
	detail, err := connect.NewErrorDetail(&syncv1.MultipartIncomplete{Missing: []uint32{2, 4}, WrongSize: []uint32{3}})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)
	got, ok := errors.AsType[MultipartIncompleteError](ReadCallError(failure))
	if !ok || !slices.Equal(got.Missing, []uint32{2, 4}) || !slices.Equal(got.WrongSize, []uint32{3}) || !errors.Is(got, failure) {
		t.Errorf("ReadCallError = %v, want both part lists and the server failure", got)
	}
}
