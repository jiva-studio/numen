package keychain

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNewSystemStore(t *testing.T) {
	store := NewSystemStore(t.TempDir())
	if store == nil {
		t.Fatal("NewSystemStore returned nil")
	}
}

func TestWaitOnTimer(t *testing.T) {
	t.Run("non-positive duration returns context error", func(t *testing.T) {
		if err := waitOnTimer(t.Context(), 0); err != nil {
			t.Errorf("waitOnTimer(0) = %v, want nil", err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		for range 50 {
			for _, wait := range []time.Duration{0, -time.Millisecond} {
				if err := waitOnTimer(ctx, wait); !errors.Is(err, context.Canceled) {
					t.Fatalf("waitOnTimer(canceled, %v) = %v, want context.Canceled", wait, err)
				}
			}
		}
	})

	t.Run("timer fires and returns nil", func(t *testing.T) {
		if err := waitOnTimer(t.Context(), time.Millisecond); err != nil {
			t.Errorf("waitOnTimer(1ms) = %v, want nil", err)
		}
	})

	t.Run("canceled context interrupts wait", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := waitOnTimer(ctx, time.Hour); !errors.Is(err, context.Canceled) {
			t.Errorf("waitOnTimer(canceled, 1h) = %v, want context.Canceled", err)
		}
	})
}
