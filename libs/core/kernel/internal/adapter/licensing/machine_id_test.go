package licensing

import (
	"context"
	"errors"
	"runtime"
	"testing"
)

func TestMachineIDSource(t *testing.T) {
	t.Run("prefers platform id over hostname", func(t *testing.T) {
		var receivedCtx context.Context
		source := machineIDSource{
			readPlatform: func(ctx context.Context) (string, error) {
				receivedCtx = ctx
				return "  device-guid-1234  \n", nil
			},
			readHostname: func() (string, error) {
				return "renamed-host", nil
			},
		}

		ctx := t.Context()
		got, err := source.read(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "device-guid-1234" {
			t.Fatalf("got machine id %q, want %q", got, "device-guid-1234")
		}
		if receivedCtx != ctx {
			t.Fatalf("expected caller context to be forwarded to platform reader")
		}
	})

	t.Run("falls back to hostname when platform id is empty", func(t *testing.T) {
		source := machineIDSource{
			readPlatform: func(ctx context.Context) (string, error) { return "   ", nil },
			readHostname: func() (string, error) { return " workstation-a ", nil },
		}

		got, err := source.read(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := "workstation-a:" + runtime.GOOS + ":" + runtime.GOARCH
		if got != want {
			t.Fatalf("got machine id %q, want %q", got, want)
		}
	})

	t.Run("falls back to os and arch when hostname fails", func(t *testing.T) {
		source := machineIDSource{
			readPlatform: func(ctx context.Context) (string, error) { return "", nil },
			readHostname: func() (string, error) { return "", errors.New("hostname unavailable") },
		}

		got, err := source.read(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := ":" + runtime.GOOS + ":" + runtime.GOARCH
		if got != want {
			t.Fatalf("got machine id %q, want %q", got, want)
		}
	})

	t.Run("propagates platform error without falling back to hostname", func(t *testing.T) {
		platformErr := errors.New("registry read failed")
		hasCalledHostname := false
		source := machineIDSource{
			readPlatform: func(ctx context.Context) (string, error) { return "", platformErr },
			readHostname: func() (string, error) {
				hasCalledHostname = true
				return "workstation-a", nil
			},
		}

		got, err := source.read(t.Context())
		if !errors.Is(err, platformErr) {
			t.Fatalf("got err %v, want %v", err, platformErr)
		}
		if got != "" {
			t.Fatalf("got machine id %q, want empty string", got)
		}
		if hasCalledHostname {
			t.Fatalf("expected hostname fallback not to run on platform error")
		}
	})

	t.Run("propagates platform deadline error without hostname fallback", func(t *testing.T) {
		source := machineIDSource{
			readPlatform: func(ctx context.Context) (string, error) { return "", context.DeadlineExceeded },
			readHostname: func() (string, error) { return "workstation-a", nil },
		}

		got, err := source.read(t.Context())
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got err %v, want %v", err, context.DeadlineExceeded)
		}
		if got != "" {
			t.Fatalf("got machine id %q, want empty string", got)
		}
	})
}

func TestAdapterGetMachineFingerprint(t *testing.T) {
	adapter := NewAdapter(nil)
	first, err := adapter.GetMachineFingerprint(t.Context())
	if err != nil {
		t.Fatalf("first GetMachineFingerprint failed: %v", err)
	}
	second, err := adapter.GetMachineFingerprint(t.Context())
	if err != nil {
		t.Fatalf("second GetMachineFingerprint failed: %v", err)
	}

	if len(first) != 64 {
		t.Fatalf("got fingerprint length %d, want 64", len(first))
	}
	if first != second {
		t.Fatalf("fingerprint changed across calls: %q vs %q", first, second)
	}
}
