package plugin_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func launchAnsweringPing(t *testing.T, protocol int32, procs *[]*os.Process) supervision.Launcher {
	t.Helper()
	pingPort := wiretest.ServePing(t, protocol)
	return func(ctx context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		cmd := wiretest.NewIdleCommand(context.WithoutCancel(ctx))
		if err := cmd.Start(); err != nil {
			return nil, nil, err
		}
		t.Cleanup(func() { wiretest.KillProcess(t, cmd.Process) })
		*procs = append(*procs, cmd.Process)
		return cmd.Process, io.NopCloser(strings.NewReader(fmt.Sprintf("NUMEN_READY port=%d\n", pingPort))), nil
	}
}

func TestEnsureActive_RefusesPluginWithMismatchedProtocol(t *testing.T) {
	cases := []struct {
		name     string
		protocol int32
		want     string
	}{
		{"a newer protocol", manifest.ProtocolVersion + 1, "uses protocol 2, its manifest declares 1"},
		{"no protocol reported", 0, "uses protocol 0, its manifest declares 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host := newDiscoveredHost(t)
			var procs []*os.Process
			host.Supervision.Processes.SetLauncher(launchAnsweringPing(t, tc.protocol, &procs))

			_, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder())
			if !errors.Is(err, manifest.ErrUnsupportedProtocol) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("EnsureActive() = %v, want %v naming %q", err, manifest.ErrUnsupportedProtocol, tc.want)
			}
			if items := host.Supervision.Health.ListItems(); len(items) != 1 || items[0].PluginID != "org.example.sample" || items[0].Text != lifecycle.DescribeFailure(manifest.ErrUnsupportedProtocol) {
				t.Fatalf("health items = %+v, want org.example.sample with the protocol reason", items)
			}
			if err := procs[0].Signal(syscall.Signal(0)); !wiretest.IsReaped(err) {
				t.Fatalf("signal the rejected process: %v, want the answer for a reaped process", err)
			}
			if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); !errors.Is(err, manifest.ErrUnsupportedProtocol) {
				t.Fatalf("second EnsureActive() = %v, want a new start that fails with %v", err, manifest.ErrUnsupportedProtocol)
			}
			if len(procs) != 2 {
				t.Fatalf("launched %d processes, want one for each use", len(procs))
			}
		})
	}
}
