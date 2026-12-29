package errorparams_test

import (
	"errors"
	"fmt"
	"maps"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol/errorparams"
)

func TestNewError_KeepsTheCodeTheKeyAndTheParams(t *testing.T) {
	t.Parallel()
	params := map[string]string{"name": "Recipes", "path": "/notes/Recipes"}

	failure := errorparams.NewError(connect.CodeFailedPrecondition, "error.folderMissing", params)

	if failure.Code() != connect.CodeFailedPrecondition || failure.Message() != "error.folderMissing" {
		t.Errorf("NewError = %v, want a failed precondition with the key", failure)
	}
	if got := errorparams.GetParams(fmt.Errorf("open: %w", failure)); !maps.Equal(got, params) {
		t.Errorf("GetParams = %v, want %v", got, params)
	}
}

func TestGetParams_ReturnsNoneForAnErrorWithoutParams(t *testing.T) {
	t.Parallel()
	for _, err := range []error{errors.New("closed"), errorparams.NewError(connect.CodeUnavailable, "error.unreachable", nil)} {
		if got := errorparams.GetParams(err); len(got) != 0 {
			t.Errorf("GetParams(%v) = %v, want none", err, got)
		}
	}
}
