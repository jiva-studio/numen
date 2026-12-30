//go:build darwin && !ios

package licensing

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"
)

const testBoundedCommandEnv = "NUMEN_TEST_BOUNDED_COMMAND_MODE"

func TestBoundedCommandHelper(t *testing.T) {
	mode := os.Getenv(testBoundedCommandEnv)
	if mode == "" {
		return
	}
	switch mode {
	case "output":
		if _, err := os.Stdout.WriteString("platform-uuid-ok\n"); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	case "hang":
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		os.Exit(0)
	default:
		os.Exit(3)
	}
}

func TestParseDarwinPlatformUUID(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   string
	}{
		{
			name: "standard ioreg output",
			output: `+-o Root  <class IORegistryEntry, id 0x100000100, retain 30>
    {
      "IOPlatformSerialNumber" = "C02TEST1234"
      "IOPlatformUUID" = "A1B2C3D4-E5F6-7890-ABCD-EF1234567890"
    }`,
			want: "A1B2C3D4-E5F6-7890-ABCD-EF1234567890",
		},
		{
			name:   "missing uuid line",
			output: `"IOPlatformSerialNumber" = "C02TEST1234"`,
			want:   "",
		},
		{
			name:   "malformed uuid line",
			output: `"IOPlatformUUID"`,
			want:   "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseDarwinPlatformUUID(tc.output)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBoundedCommandSuccess(t *testing.T) {
	t.Setenv(testBoundedCommandEnv, "output")
	cmd := boundedCommand{
		timeout: machineIDCommandTimeout,
		name:    os.Args[0],
		args:    []string{"-test.run=^TestBoundedCommandHelper$"},
	}

	output, err := cmd.run(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(output) != "platform-uuid-ok\n" {
		t.Fatalf("got output %q, want %q", string(output), "platform-uuid-ok\n")
	}
}

func TestBoundedCommandTimeout(t *testing.T) {
	t.Setenv(testBoundedCommandEnv, "hang")
	cmd := boundedCommand{
		timeout: 50 * time.Millisecond,
		name:    os.Args[0],
		args:    []string{"-test.run=^TestBoundedCommandHelper$"},
	}

	_, err := cmd.run(t.Context())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got err %v, want %v", err, context.DeadlineExceeded)
	}
}

func TestBoundedCommandCallerDeadline(t *testing.T) {
	t.Setenv(testBoundedCommandEnv, "hang")
	cmd := boundedCommand{
		timeout: machineIDCommandTimeout,
		name:    os.Args[0],
		args:    []string{"-test.run=^TestBoundedCommandHelper$"},
	}

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	_, err := cmd.run(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got err %v, want %v", err, context.DeadlineExceeded)
	}
}

func TestBoundedCommandCallerCancellation(t *testing.T) {
	t.Setenv(testBoundedCommandEnv, "hang")
	cmd := boundedCommand{
		timeout: machineIDCommandTimeout,
		name:    os.Args[0],
		args:    []string{"-test.run=^TestBoundedCommandHelper$"},
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := cmd.run(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got err %v, want %v", err, context.Canceled)
	}
}
