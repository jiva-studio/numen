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
