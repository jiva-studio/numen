package accountprotocol

import (
	"errors"
	"testing"

	"connectrpc.com/connect"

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
		t.Errorf("ReadError = %v, want no ErrUnauthenticated: the refusal says why", err)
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
