package syncprotocol

import (
	"errors"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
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
