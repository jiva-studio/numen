package clock_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/clock"
)

func TestWait_ReturnsTheErrorOfItsContextWhenItEndsBeforeTheWait(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := (clock.System{}).Wait(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("Wait() = %v, want the error of its context", err)
	}
}
