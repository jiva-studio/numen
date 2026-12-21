package cloud

import (
	"errors"
	"testing"
)

func TestGetRelayError_ReturnsAFailureOfAnotherKindAsItCame(t *testing.T) {
	t.Parallel()
	failed := errors.New("the relay failed")

	if err := getRelayError(failed); !errors.Is(err, failed) {
		t.Errorf("getRelayError = %v, want the failure itself", err)
	}
}
