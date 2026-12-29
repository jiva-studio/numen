package rpcerror_test

import (
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/rpcerror"
	"github.com/jiva-studio/numen/libs/shared/protocol/errorparams"
)

func TestAnErrorCarriesItsCodeAndItsCause(t *testing.T) {
	cause := errors.New("no model")
	err := fmt.Errorf("embed: %w", rpcerror.New(rpcerror.FailedPrecondition, cause))
	if got := connect.CodeOf(err); got != connect.CodeFailedPrecondition {
		t.Errorf("code %v, want %v", got, connect.CodeFailedPrecondition)
	}
	if !errors.Is(err, cause) {
		t.Error("the cause is not reachable through the error")
	}
}

func TestNewKeyError_ReturnsTheCodeTheKeyAndTheParams(t *testing.T) {
	err := rpcerror.NewKeyError(rpcerror.FailedPrecondition, "error.folderMissing", map[string]string{"name": "Recipes"})
	if err.Error() != "failed_precondition: error.folderMissing" {
		t.Errorf("the error is %v, want a failed precondition with the key", err)
	}
	if got := errorparams.GetParams(err); len(got) != 1 || got["name"] != "Recipes" {
		t.Errorf("the params are %v, want the name", got)
	}
}

func TestEveryCodeReadsAsTheCodeOfTheClient(t *testing.T) {
	for code, want := range map[rpcerror.Code]connect.Code{
		rpcerror.Canceled:           connect.CodeCanceled,
		rpcerror.DeadlineExceeded:   connect.CodeDeadlineExceeded,
		rpcerror.FailedPrecondition: connect.CodeFailedPrecondition,
		rpcerror.Internal:           connect.CodeInternal,
		rpcerror.Unavailable:        connect.CodeUnavailable,
		rpcerror.Unauthenticated:    connect.CodeUnauthenticated,
		rpcerror.InvalidArgument:    connect.CodeInvalidArgument,
	} {
		if got := connect.CodeOf(rpcerror.New(code, errors.New("failed"))); got != want {
			t.Errorf("%v reads as %v, want %v", code, got, want)
		}
	}
}
