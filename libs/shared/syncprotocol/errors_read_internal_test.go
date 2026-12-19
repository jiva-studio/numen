package syncprotocol

import (
	"errors"
	"testing"

	"connectrpc.com/connect"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

func newChainStaleFailure(t *testing.T, chain []byte) *connect.Error {
	t.Helper()
	failure := connect.NewError(connect.CodeFailedPrecondition, errors.New("the chain is stale"))
	detail, err := connect.NewErrorDetail(&syncv1.ChainStale{Chain: chain})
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

func TestReadCallErrorKeepsTheChainOfTheServerOfAChainStaleDetail(t *testing.T) {
	err := ReadCallError(newChainStaleFailure(t, []byte("winner-chain")))

	if stale, isStale := errors.AsType[ChainStaleError](err); !isStale || string(stale.Head) != "winner-chain" {
		t.Errorf("ReadCallError = %v, want ChainStaleError with the chain of the server", err)
	}
}

func newRevokeBoundaryStaleFailure(t *testing.T) *connect.Error {
	t.Helper()
	failure := connect.NewError(connect.CodeFailedPrecondition, errors.New("a log moved past the boundary"))
	detail, err := connect.NewErrorDetail(&syncv1.RevokeBoundaryStale{})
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

func TestReadCallErrorMapsARevokeBoundaryStaleDetail(t *testing.T) {
	if err := ReadCallError(newRevokeBoundaryStaleFailure(t)); !errors.Is(err, ErrRevokeBoundaryStale) {
		t.Errorf("ReadCallError = %v, want ErrRevokeBoundaryStale", err)
	}
}

func newAccountDeletedFailure(t *testing.T) *connect.Error {
	t.Helper()
	failure := connect.NewError(connect.CodeUnauthenticated, errors.New("the account is being deleted"))
	detail, err := connect.NewErrorDetail(&syncv1.AccountDeleted{})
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
