package connection

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
)

func TestGetFailureReturnsTheErrorOfACanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := getFailure(ctx, connection.FailureReasonRateLimited); !errors.Is(err, context.Canceled) {
		t.Errorf("getFailure = %v, want context.Canceled", err)
	}
}
